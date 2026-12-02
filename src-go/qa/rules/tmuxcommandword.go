package rules

import (
	"go/ast"
	"go/types"
	"path"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// tmuxGlobalValued are tmux's own options that take the next argument as their value. Its
// global options are read by getopt, not by its command parser, so their values are not
// command words.
var tmuxGlobalValued = []string{"-L", "-S", "-f", "-c", "-T"}

// The escapes of internal/tmuxccy: one word, and a list of words.
const (
	tmuxWordFunc  = "commandWord"
	tmuxWordsFunc = "commandWords"
)

// TmuxCommandWord keeps every word handed to tmux's command parser escaped.
var TmuxCommandWord = &analysis.Analyzer{
	Name: "project_tmux_command_word",
	Doc: `project_tmux_command_word flags a word of a tmux command that is not spelled in the source and is not escaped.

tmux reads its arguments after its own options as commands: a word ending in ';' ends the
command it is in, and the words after it are read as the next command. A replayed record word
'x;' ended new-session, and the words after it ran as tmux commands, run-shell among them, so a
host command (Plan 00266 security review, finding 2).

Flagged, in every execx.Cmd literal that runs tmux (its Name, or a word of its Args, is a
constant whose base name is tmux, as under systemd-run or env), outside tests: each element of
the argv after tmux and its own options (the value after -L, -S, -f, -c or -T excepted) that
is not a string constant and is not a call to internal/tmuxccy's commandWord (one word) or
commandWords (a list). An argv the source does not show (a variable, another call) is flagged
the same way, so it is built where its words can be judged.

Not caught: a tmux command line built as text (a unit file's ExecStart), and tmux run from a
shell, which .semgrep/bash-conventions.yml's tmux-command-word-unescaped holds.

How to fix: pass the word through commandWord, a list through commandWords.`,
	Run:        perPass(runTmuxCommandWord),
	ResultType: noResultType,
}

func runTmuxCommandWord(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && isCmdType(pass.TypesInfo.TypeOf(lit)) {
				checkTmuxWords(pass, lit)
			}
			return true
		})
	}
}

// argvItem is one element of an argv expression, or a slice spread into it (spread).
type argvItem struct {
	expr   ast.Expr
	spread bool
}

// argvItems is an argv expression as the source shows it: a literal's elements, through append
// and slices.Concat; anything else is one spread item.
func argvItems(pass *analysis.Pass, e ast.Expr) []argvItem {
	if e == nil {
		return nil
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		items := make([]argvItem, 0, len(x.Elts))
		for _, elt := range x.Elts {
			items = append(items, argvItem{expr: elt})
		}
		return items
	case *ast.CallExpr:
		if items, shown := argvCallItems(pass, x); shown {
			return items
		}
	}
	return []argvItem{{expr: e, spread: true}}
}

// argvCallItems is the items of an append or a slices.Concat; false for any other call.
func argvCallItems(pass *analysis.Pass, call *ast.CallExpr) ([]argvItem, bool) {
	if isAppend(pass, call) {
		items := argvItems(pass, call.Args[0])
		for i, a := range call.Args[1:] {
			if call.Ellipsis.IsValid() && i == len(call.Args)-2 {
				items = append(items, argvItems(pass, a)...)
				continue
			}
			items = append(items, argvItem{expr: a})
		}
		return items, true
	}
	if isPkgFunc(calledFunc(pass, call), "slices", "Concat") {
		var items []argvItem
		for _, a := range call.Args {
			items = append(items, argvItems(pass, a)...)
		}
		return items, true
	}
	return nil, false
}

// tmuxWordsStart is the index of the first argv item tmux's command parser reads: after the
// program tmux (the Name, or a constant word) and its own options. False when tmux is not run.
func tmuxWordsStart(pass *analysis.Pass, name ast.Expr, items []argvItem) (int, bool) {
	start := -1
	if s, ok := constString(pass, name); ok && path.Base(s) == tmuxProgram {
		start = 0
	}
	for i := 0; start < 0 && i < len(items); i++ {
		if s, ok := constString(pass, items[i].expr); ok && !items[i].spread && path.Base(s) == tmuxProgram {
			start = i + 1
		}
	}
	if start < 0 {
		return 0, false
	}
	for start < len(items) {
		s, ok := constString(pass, items[start].expr)
		if !ok || items[start].spread || len(s) < 2 || s[0] != '-' {
			break
		}
		start++
		if slices.Contains(tmuxGlobalValued, s) {
			start++
		}
	}
	return start, true
}

const tmuxProgram = "tmux"

func checkTmuxWords(pass *analysis.Pass, lit *ast.CompositeLit) {
	name, args := cmdNameArgs(lit)
	if name == nil {
		return
	}
	items := argvItems(pass, args)
	start, runsTmux := tmuxWordsStart(pass, name, items)
	if !runsTmux {
		return
	}
	for _, it := range items[min(start, len(items)):] {
		if _, isConst := constString(pass, it.expr); isConst && !it.spread {
			continue
		}
		if isTmuxEscape(pass, it) {
			continue
		}
		pass.Reportf(it.expr.Pos(), "this word reaches tmux's command parser unescaped: a word ending in ';' ends the command and the words after it run as tmux commands (Plan 00266 finding 2). Pass it through tmuxccy's %s, a list through %s", tmuxWordFunc, tmuxWordsFunc)
	}
}

// isTmuxEscape is whether the item is internal/tmuxccy's escape of one word, or of a list
// spread into the argv.
func isTmuxEscape(pass *analysis.Pass, it argvItem) bool {
	call, ok := ast.Unparen(it.expr).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(pass, call)
	want := tmuxWordFunc
	if it.spread {
		want = tmuxWordsFunc
	}
	return fn != nil && fn.Name() == want && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), tmuxOwner) && isPlainFunc(fn)
}

func isPlainFunc(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() == nil
}
