package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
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
its local helpers included, is flagged like any other function) or to fmt.Errorf. Code that runs semgrep in JSON mode is a
function declaration, or a function literal held by a package-level variable, that holds the
string constant "semgrep" and a constant "--json", "--json-output" or "--json-output=<file>",
directly or in the initialiser of a package-level variable it names (an argv the package holds).
Test files and package semgrepreport itself are judged too.

Flagged, so, are a comparison with the status, a switch on it, a copy into a variable, a write to
it, the status handed to any other function (a local helper that compares it, slices.Contains
over the passing statuses), an index or map lookup keyed by it, a composite literal's field (but
the settled ones below) and a return: each judges the status, or carries it to code that judges it, outside the judge.

In JSON mode semgrep writes the cause of an abnormal exit (2 or more: a rule it cannot load, a
target it cannot read, an internal fault) into the report's errors array, on stdout or in the
--json-output file, and with --quiet stderr is usually empty. Code that judges the exit status
itself prints "semgrep failed (exit 2)" and whatever stderr held, and the cause is lost; a run a
signal killed (the runner's -1) can be taken as a pass (issue #706: qa-changed's argv-leak gate
failed once with that bare line and passed on a rerun, with nothing to diagnose).

Not flagged: an argument to fmt.Errorf, which formats the status into an error and decides
nothing (its result is an error, so no comparison downstream reads the status); a composite
literal's element or field value carrying the status of a result (a plain variable) in the body of
an if whose condition is semgrepreport.ExitError or NonzeroExitError for that result's status
compared != nil (called there, or held by a variable the if's init defines), or is that result's
TimedOut: in the first the judge has already decided the run failed and built the error naming
the report's errors and stderr, so the carried status is a judged failure's, never a pass the
judge did not make, and no cause is lost; in the second the deadline killed semgrep and the
timeout is the cause, and a partial report a timed-out run may have written is not read by this
rule at all (it judges only the status's use) (a
comparison, a call or a return in those bodies stays flagged: a kill compared to -1 there is still
taken as a pass); semgrep in text mode (--version); another program; a Code field of another type
than proc.Result.

Not caught: a run whose argv is built in one function and whose Result is judged in another
(neither holds both the program name and the use; the cross-function rule, over go/analysis
facts, is the next wider rule and is not built), a program name or flag computed at run time, a
status read through another type than proc.Result, a status read through a struct embedding
proc.Result (the field is judged by the selection's receiver type, the outer struct, not by the
Code field's own object), semgrep named by a constant path such as /usr/bin/semgrep (the scope
asks for a constant exactly "semgrep", not its base name), an argv held in another package's
variable (only the current package's variable initialisers are read; another's needs an exported
object fact), a status rewritten by a runner wrapper that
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
}

func runSemgrepExitJudged(pass *analysis.Pass) {
	held := packageVarValues(pass)
	for _, scope := range semgrepScopes(pass) {
		if runsSemgrepJSON(pass, scope, held) {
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

// runsSemgrepJSON is whether scope names semgrep and one of its JSON output flags, itself or in
// the initialiser of a package-level variable it names.
func runsSemgrepJSON(pass *analysis.Pass, scope ast.Node, held map[types.Object]ast.Expr) bool {
	names, json := false, false
	seen := map[types.Object]bool{}
	var visit func(ast.Node)
	visit = func(root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if obj := pass.TypesInfo.Uses[id]; obj != nil && held[obj] != nil && !seen[obj] {
					seen[obj] = true
					visit(held[obj])
				}
			}
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			switch text := constText(pass, e); {
			case text == "semgrep":
				names = true
			case text == "--json", text == "--json-output", strings.HasPrefix(text, "--json-output="):
				json = true
			}
			return true
		})
	}
	visit(scope)
	return names && json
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
		if sel, ok := n.(*ast.SelectorExpr); ok && isResultField(pass, sel, "Code") &&
			!handedToJudge(pass, sel, stack) && !settledLiteral(pass, sel, stack) {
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

// settledLiteral is whether e, under the nodes of stack (innermost last), is a composite literal's
// element or field value in the body of an if statement that settles the same result: a judge of
// semgrepreport returned non-nil for its status, or its TimedOut is set. A function literal in
// between ends the search: its body runs when it is called, not where it stands.
func settledLiteral(pass *analysis.Pass, e *ast.SelectorExpr, stack []ast.Node) bool {
	result := resultObj(pass, e)
	if result == nil || !inLiteral(e, stack) {
		return false
	}
	var child ast.Node = e
	for i := len(stack) - 1; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *ast.FuncLit:
			return false
		case *ast.IfStmt:
			if child == p.Body && settles(pass, p, result) {
				return true
			}
		}
		child = stack[i]
	}
	return false
}

// inLiteral is whether e, under the nodes of stack (innermost last), is (through parentheses) an
// element or a field value of a composite literal, never a key.
func inLiteral(e ast.Expr, stack []ast.Node) bool {
	var child ast.Node = e
	for i := len(stack) - 1; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *ast.ParenExpr:
			child = p
		case *ast.KeyValueExpr:
			if p.Value != child || i == 0 {
				return false
			}
			_, isLit := stack[i-1].(*ast.CompositeLit)
			return isLit
		case *ast.CompositeLit:
			return slices.ContainsFunc(p.Elts, func(x ast.Expr) bool { return ast.Node(x) == child })
		default:
			return false
		}
	}
	return false
}

// settles is whether the if statement's condition is result's TimedOut, or is a judge's error
// for result's status (called in the condition, or held by a variable its init defines) compared
// != nil.
func settles(pass *analysis.Pass, ifs *ast.IfStmt, result types.Object) bool {
	cond := ast.Unparen(ifs.Cond)
	if sel, ok := cond.(*ast.SelectorExpr); ok {
		return isResultField(pass, sel, "TimedOut") && resultObj(pass, sel) == result
	}
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ || !pass.TypesInfo.Types[bin.Y].IsNil() {
		return false
	}
	call := judgeCall(pass, ifs.Init, bin.X)
	if call == nil || len(call.Args) == 0 || !isJudge(calledFunc(pass, call)) {
		return false
	}
	status, ok := ast.Unparen(call.Args[0]).(*ast.SelectorExpr)
	return ok && isResultField(pass, status, "Code") && resultObj(pass, status) == result
}

// judgeCall is the call e is, or the call the init statement defines e by (`v := f(...)`).
func judgeCall(pass *analysis.Pass, init ast.Stmt, e ast.Expr) *ast.CallExpr {
	e = ast.Unparen(e)
	if call, ok := e.(*ast.CallExpr); ok {
		return call
	}
	id, ok := e.(*ast.Ident)
	as, isAssign := init.(*ast.AssignStmt)
	if !ok || !isAssign || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return nil
	}
	defined, ok := as.Lhs[0].(*ast.Ident)
	if !ok || pass.TypesInfo.Defs[defined] == nil || pass.TypesInfo.Defs[defined] != pass.TypesInfo.Uses[id] {
		return nil
	}
	if call, isCall := ast.Unparen(as.Rhs[0]).(*ast.CallExpr); isCall {
		return call
	}
	return nil
}

// isJudge is whether fn is semgrepreport's ExitError or NonzeroExitError.
func isJudge(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || !ownedBy(fn.Pkg().Path(), semgrepReportPkg) {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() == nil && (fn.Name() == "ExitError" || fn.Name() == "NonzeroExitError")
}

// resultObj is the variable sel selects from, when it selects from a plain identifier.
func resultObj(pass *analysis.Pass, sel *ast.SelectorExpr) types.Object {
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok {
		return nil
	}
	return pass.TypesInfo.Uses[id]
}

// isResultField is whether e selects the named field of the runner's proc.Result.
func isResultField(pass *analysis.Pass, e ast.Expr, name string) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	selection := pass.TypesInfo.Selections[sel]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	recv := selection.Recv()
	if p, isPtr := recv.(*types.Pointer); isPtr {
		recv = p.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Name() != "Result" || named.Obj().Pkg() == nil {
		return false
	}
	return ownedBy(named.Obj().Pkg().Path(), procPkg)
}
