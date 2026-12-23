package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const launcherOutputFix = " (project_launcher_output_captured): the program it starts inherits a captured stream and keeps it open, so the run waits for it and fails when its WaitDelay expires although the launch worked; give Stdout and Stderr an *os.File (/dev/null, a log file, the terminal) and judge the launch by its own check"

// LauncherOutput flags an execx.Cmd of a launcher whose output streams are not both files.
var LauncherOutput = &analysis.Analyzer{
	Name: "project_launcher_output_captured",
	Doc: `project_launcher_output_captured flags an internal/execx Cmd literal that runs a launcher
(gio launch or gio open, xdg-open, gtk-launch, setsid -f or --fork, anywhere in its words, so
systemd-run ... -- setsid -w gio launch counts) whose Stdout or Stderr is not given a value of
static type *os.File, in the literal or by an assignment to the variable the literal is
assigned to, in the same function.

A launcher returns while the program it starts runs on, and that program inherits the
launcher's output streams. A stream that is not an *os.File (left nil, so captured; a buffer;
io.Discard; any io.Writer) is a pipe the runner copies from, and the copy ends only when every
holder has closed it: the started program never does, so the run waits out its WaitDelay and
reports "a process it started still held its output" for a launch that worked. The defect it
exists for: teamchat-lightning's reopen ran gio launch captured, and a deploy aborted after every
window had opened (Plan 00276). The sweep found ftp-camera's geeqie (io.Discard) and open's gio
launch (the person's streams as io.Writer).

Only literals are judged; the words are the constant Name and the constant elements of an Args
slice literal. Not caught: a launcher whose name or arguments are built at run time, a Cmd built
field by field without a literal, a stream set in another function. Test files are not judged.

How to fix: Stdout and Stderr from os.OpenFile(os.DevNull, ...), a log file, or a field typed
*os.File, and judge success by a check of the started program, not by its output.`,
	Run:        perPass(runLauncherOutput),
	ResultType: noResultType,
}

func runLauncherOutput(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				judgeLauncherOutput(pass, fd.Body)
			}
		}
	}
}

// judgeLauncherOutput reports each launcher literal in body whose two streams are not both files.
func judgeLauncherOutput(pass *analysis.Pass, body *ast.BlockStmt) {
	litVar := map[*ast.CompositeLit]types.Object{}
	later := map[types.Object]map[string]ast.Expr{}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, lhs := range as.Lhs {
			recordLauncherAssign(pass, lhs, as.Rhs[i], litVar, later)
		}
		return true
	})
	ast.Inspect(body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok && isExecxCmd(pass.TypesInfo.TypeOf(lit)) {
			judgeLauncherLit(pass, lit, later[litVar[lit]])
		}
		return true
	})
}

// judgeLauncherLit reports lit when it runs a launcher and its streams, with those assigned
// later, are not both files.
func judgeLauncherLit(pass *analysis.Pass, lit *ast.CompositeLit, assigned map[string]ast.Expr) {
	fields := map[string]ast.Expr{}
	for _, elt := range lit.Elts {
		if kv, isKV := elt.(*ast.KeyValueExpr); isKV {
			if key, isIdent := kv.Key.(*ast.Ident); isIdent {
				fields[key.Name] = kv.Value
			}
		}
	}
	if !isLauncher(launcherWords(pass, fields)) {
		return
	}
	for name, v := range assigned {
		fields[name] = v
	}
	if !isFileStream(pass, fields["Stdout"]) || !isFileStream(pass, fields["Stderr"]) {
		pass.Reportf(lit.Pos(), "launcher run with its output captured%s", launcherOutputFix)
	}
}

// recordLauncherAssign notes a Cmd literal assigned to a variable, and a stream assigned to a
// variable's field.
func recordLauncherAssign(pass *analysis.Pass, lhs, rhs ast.Expr, litVar map[*ast.CompositeLit]types.Object, later map[types.Object]map[string]ast.Expr) {
	if id, isIdent := lhs.(*ast.Ident); isIdent {
		if lit, isLit := ast.Unparen(rhs).(*ast.CompositeLit); isLit {
			if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
				litVar[lit] = obj
			}
		}
		return
	}
	sel, isSel := lhs.(*ast.SelectorExpr)
	if !isSel || (sel.Sel.Name != "Stdout" && sel.Sel.Name != "Stderr") {
		return
	}
	id, isIdent := sel.X.(*ast.Ident)
	if !isIdent {
		return
	}
	obj := pass.TypesInfo.ObjectOf(id)
	if obj == nil {
		return
	}
	if later[obj] == nil {
		later[obj] = map[string]ast.Expr{}
	}
	later[obj][sel.Sel.Name] = rhs
}

// launcherWords is the Cmd's constant words: its Name, then its Args slice literal's elements, an
// element that is not a constant string being "".
func launcherWords(pass *analysis.Pass, fields map[string]ast.Expr) []string {
	words := []string{wordOf(pass, fields["Name"])}
	if args, ok := fields["Args"].(*ast.CompositeLit); ok {
		for _, e := range args.Elts {
			words = append(words, wordOf(pass, e))
		}
	}
	return words
}

// wordOf is e's constant string value, or "" when e is absent or not a constant string.
func wordOf(pass *analysis.Pass, e ast.Expr) string {
	if e == nil {
		return ""
	}
	s, ok := constString(pass, e)
	if !ok {
		return ""
	}
	return s
}

// isLauncher is whether words start a program that outlives the command: gio launch or open,
// xdg-open, gtk-launch, setsid -f.
func isLauncher(words []string) bool {
	for i, w := range words {
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch {
		case w == "xdg-open", w == "gtk-launch":
			return true
		case w == "gio" && (next == "launch" || next == "open"):
			return true
		case w == "setsid" && (next == "-f" || next == "--fork"):
			return true
		}
	}
	return false
}

// isFileStream is whether e is present and of static type *os.File.
func isFileStream(pass *analysis.Pass, e ast.Expr) bool {
	return e != nil && isOSFile(pass.TypesInfo.TypeOf(e))
}
