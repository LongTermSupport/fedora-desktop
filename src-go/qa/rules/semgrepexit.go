package rules

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// procPkg owns the runner's Result, whose Code field is a command's exit status.
const procPkg = "qa/internal/proc"

const semgrepExitMessage = "semgrep's exit status judged outside semgrepreport's ExitError or NonzeroExitError in code that runs semgrep in JSON mode (project_semgrep_exit_judged): on an abnormal exit the cause is in the report's errors, not on stderr; hand the status to semgrepreport.ExitError (or NonzeroExitError)"

// SemgrepExitJudged holds the judgement of a JSON-mode semgrep run's exit status to semgrepreport.
var SemgrepExitJudged = &analysis.Analyzer{
	Name: "project_semgrep_exit_judged",
	Doc: `project_semgrep_exit_judged flags, in code that runs semgrep in JSON mode, every use of the
exit status of a run (the Code field of the runner's proc.Result) other than as an argument to
semgrepreport.ExitError or NonzeroExitError (by object: any other function of semgrepreport,
its local helpers included, is flagged like any other function) or to fmt.Errorf. The field is
judged by itself, so a status read through a struct that embeds a Result is one too. Code that
runs semgrep in JSON mode is a function declaration, or a function literal held by a package-level
variable, that holds a string constant whose base name is "semgrep" (a path to it included) and a
constant "--json", "--json-output" or "--json-output=<file>", directly or in the initialiser of a
package-level variable it names, of this package or another (an argv a package holds). Test files
and package semgrepreport itself are judged too.

Flagged, so, are a comparison with the status, a switch on it, a copy into a variable, a write to
it, the status handed to any other function (a local helper that compares it, slices.Contains
over the passing statuses), an index or map lookup keyed by it, a composite literal's field and a
return: each judges the status, or carries it to code that judges it, outside the judge. That
holds after the judge has failed the run too, and under the run's deadline: a status carried on
from there can be compared, and a kill's -1 taken as a pass.

In JSON mode semgrep writes the cause of an abnormal exit (2 or more: a rule it cannot load, a
target it cannot read, an internal fault) into the report's errors array, on stdout or in the
--json-output file, and with --quiet stderr is usually empty. Code that judges the exit status
itself prints "semgrep failed (exit 2)" and whatever stderr held, and the cause is lost; a run a
signal killed (the runner's -1) can be taken as a pass (issue #706: qa-changed's argv-leak gate
failed once with that bare line and passed on a rerun, with nothing to diagnose).

Not flagged: an argument to fmt.Errorf, which formats the status into an error and decides
nothing (its result is an error, so no comparison downstream reads the status); semgrep in text
mode (--version); another program; a Code field of another type than proc.Result.

Not caught: a run whose argv is built in one function and whose Result is judged in another
(neither holds both the program name and the use; the cross-function rule, over go/analysis
facts, is the next wider rule and is not built), a program name or flag computed at run time, a
status read through another type than proc.Result, a status rewritten by a runner wrapper that
never names semgrep (issue #713), and a semgrep run by a program in another language (none
exists: every scripts/qa-*.bash naming semgrep runs a Go tool).

How to fix: pass the status, the report (stdout, or the --json-output file's contents) and
stderr to semgrepreport.ExitError, which is nil for 0 and 1, or to
semgrepreport.NonzeroExitError for a gate that takes exit 1 as a failure too (SPEC-qa-patterns
B6). Either names the status (or a kill by a signal), each error the report holds (or the report
as written when it is not one) and stderr. A check result that must carry a failure carries the
check's own failure code, not semgrep's status.`,
	Run:        perPass(runSemgrepExitJudged),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(semgrepArgvFact)},
}

// semgrepArgvFact marks an exported package-level variable whose value holds words of a JSON-mode
// semgrep argv: the program's name, a JSON output flag, or both.
type semgrepArgvFact struct{ Program, JSON bool }

func (*semgrepArgvFact) AFact() {}

func (f *semgrepArgvFact) String() string {
	return fmt.Sprintf("holds semgrep argv words (program %v, JSON flag %v)", f.Program, f.JSON)
}

// add records the words of more in f.
func (f *semgrepArgvFact) add(more semgrepArgvFact) {
	f.Program = f.Program || more.Program
	f.JSON = f.JSON || more.JSON
}

func runSemgrepExitJudged(pass *analysis.Pass) {
	held := packageVarValues(pass)
	for v, value := range held {
		if words := semgrepWords(pass, value, held); v.Exported() && (words.Program || words.JSON) {
			pass.ExportObjectFact(v, &words)
		}
	}
	for _, scope := range semgrepScopes(pass) {
		if words := semgrepWords(pass, scope, held); words.Program && words.JSON {
			for _, n := range exitUses(pass, scope) {
				pass.Reportf(n.Pos(), semgrepExitMessage)
			}
		}
	}
}

// semgrepScopes is every function declaration's body and every function literal a package-level
// declaration holds: the units a run and its judgement are looked for in together.
func semgrepScopes(pass *analysis.Pass) []ast.Node {
	var scopes []ast.Node
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					scopes = append(scopes, d.Body)
				}
			case *ast.GenDecl:
				ast.Inspect(d, func(n ast.Node) bool {
					if lit, ok := n.(*ast.FuncLit); ok {
						scopes = append(scopes, lit.Body)
						return false
					}
					return true
				})
			}
		}
	}
	return scopes
}

// packageVarValues is the initialiser of each package-level variable, by its object.
func packageVarValues(pass *analysis.Pass) map[types.Object]ast.Expr {
	held := map[types.Object]ast.Expr{}
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			if gd, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gd.Specs {
					addValues(pass, spec, held)
				}
			}
		}
	}
	return held
}

// addValues records in held the initialiser of each variable spec declares one for.
func addValues(pass *analysis.Pass, spec ast.Spec, held map[types.Object]ast.Expr) {
	vs, ok := spec.(*ast.ValueSpec)
	if !ok || len(vs.Values) != len(vs.Names) {
		return
	}
	for i, name := range vs.Names {
		if obj := pass.TypesInfo.Defs[name]; obj != nil {
			held[obj] = vs.Values[i]
		}
	}
}

// semgrepWords is which of a JSON-mode semgrep argv's words root holds, itself or in the value of
// a package-level variable it names: this package's by its initialiser, another's by its fact.
func semgrepWords(pass *analysis.Pass, root ast.Node, held map[types.Object]ast.Expr) semgrepArgvFact {
	var words semgrepArgvFact
	seen := map[*types.Var]bool{}
	unread := []ast.Node{root}
	for len(unread) > 0 {
		next := unread[0]
		unread = unread[1:]
		for n := range ast.Preorder(next) {
			if e, ok := n.(ast.Expr); ok {
				words.add(argvWord(constText(pass, e)))
			}
			v := usedVar(pass, n)
			if v == nil || seen[v] {
				continue
			}
			seen[v] = true
			var far semgrepArgvFact
			if value := held[v]; value != nil {
				unread = append(unread, value)
			} else if v.Pkg() != nil && v.Pkg() != pass.Pkg && pass.ImportObjectFact(v, &far) {
				words.add(far)
			}
		}
	}
	return words
}

// usedVar is the variable n is a use of, or nil.
func usedVar(pass *analysis.Pass, n ast.Node) *types.Var {
	id, ok := n.(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := pass.TypesInfo.Uses[id].(*types.Var)
	if !ok {
		return nil
	}
	return v
}

// argvWord is which word of a JSON-mode semgrep argv text is, if any.
func argvWord(text string) semgrepArgvFact {
	return semgrepArgvFact{
		Program: path.Base(text) == "semgrep",
		JSON:    text == "--json" || text == "--json-output" || strings.HasPrefix(text, "--json-output="),
	}
}

// exitUses is every use in scope of a proc.Result's Code that is not handed to a judge.
func exitUses(pass *analysis.Pass, scope ast.Node) []ast.Node {
	var found []ast.Node
	var stack []ast.Node
	ast.Inspect(scope, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && isResultCode(pass, sel) && !handedToJudge(pass, sel, stack) {
			found = append(found, sel)
		}
		stack = append(stack, n)
		return true
	})
	return found
}

// handedToJudge is whether e, under the nodes of stack (innermost last), is an argument (through
// parentheses) of a call to semgrepreport's ExitError or NonzeroExitError, or to fmt.Errorf.
func handedToJudge(pass *analysis.Pass, e ast.Expr, stack []ast.Node) bool {
	var child ast.Node = e
	for i := len(stack) - 1; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *ast.ParenExpr:
			child = p
			continue
		case *ast.CallExpr:
			if p.Fun == child {
				return false
			}
			fn := calledFunc(pass, p)
			return isJudge(fn) || isPkgFunc(fn, "fmt", "Errorf")
		}
		return false
	}
	return false
}

// isJudge is whether fn is semgrepreport's ExitError or NonzeroExitError.
func isJudge(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || !ownedBy(fn.Pkg().Path(), semgrepReportPkg) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() == nil && (fn.Name() == "ExitError" || fn.Name() == "NonzeroExitError")
}

// isResultCode is whether sel selects the Code field of the runner's proc.Result, by the field
// itself: a struct that embeds a Result promotes that same field.
func isResultCode(pass *analysis.Pass, sel *ast.SelectorExpr) bool {
	selection := pass.TypesInfo.Selections[sel]
	if sel.Sel.Name != "Code" || selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	field := selection.Obj()
	if field.Pkg() == nil || !ownedBy(field.Pkg().Path(), procPkg) {
		return false
	}
	result := field.Pkg().Scope().Lookup("Result")
	if result == nil {
		return false
	}
	fields, ok := result.Type().Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range fields.Fields() {
		if f == field {
			return true
		}
	}
	return false
}
