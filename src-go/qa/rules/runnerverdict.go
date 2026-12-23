package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// procPkg is the qa module's process runner, whose Result carries the runner's verdicts.
const procPkg = "qa/internal/proc"

const runnerVerdictMessage = "a run's exit status read without both runner verdicts: a run the runner cut short (TimedOut, Leftover) is taken for the command's own exit (project_runner_verdict_dropped); treat res.TimedOut and res.Leftover as a failure of the command before reading res.Code"

// RunnerVerdictDropped flags an exit status of the qa runner read without its two verdicts.
var RunnerVerdictDropped = &analysis.Analyzer{
	Name: "project_runner_verdict_dropped",
	Doc: `project_runner_verdict_dropped flags, outside test files, a read of the Code of a qa runner
Result (qa/internal/proc) in a function that does not also read both of that Result's runner
verdicts, TimedOut and Leftover, and does not hand the Result on whole (return it, pass it to a
call, store or assign it), where the code that reads it is judged instead.

The runner keeps two verdicts beside the child's exit status: TimedOut, that the deadline passed
and the command's process group was killed, and Leftover, that the command ended but a process it
started kept its output open, so the runner killed it ("A caller treats it as a failure of the
command"). Code that reads the status alone takes a run the runner cut short for the command's
own exit: a leftover run that exited 0 passes, and a git that answered 1 before a leftover was
killed reads as "not an ancestor" (issue #718: qa-go-vuln printed GO-VULN-OK for a leftover run
with code 0).

A Result is followed through a local variable, a parameter, or a field or other selector
expression (s.last), within one function declaration and the function literals inside it. A
Code read off a call (run().Code) is always reported: its verdicts cannot be read.

Not caught: a Result held in a map, a slice element, a channel or an interface, a verdict read in
one function and the Code in another that is handed only the Code (an int or a bool built from
it), a variable reused for two runs whose first run's verdicts are read and the second's not,
and the kit's execx, which reports a leftover as exec.ErrWaitDelay beside its result.

How to fix: before reading res.Code, treat res.TimedOut and res.Leftover as a failure of the
command, an error naming which, never a status; or hand the Result whole to the function that
judges it.`,
	Run:        perPass(runRunnerVerdictDropped),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(judgesRunFact)},
}

// resultUse is what one function does with one Result: where it first reads Code, whether it
// reads each verdict, hands the Result on, returns it, or got it from a function that judged it.
type resultUse struct {
	code               ast.Node
	leftover, timedOut bool
	handedOn, returned bool
	judged             bool
}

// judgesRunFact marks a function that returns a Result it read both runner verdicts of, so a
// Result its callers get from it is judged already.
type judgesRunFact struct{}

func (*judgesRunFact) AFact() {}

func (*judgesRunFact) String() string { return "judgesRun" }

func runRunnerVerdictDropped(pass *analysis.Pass) {
	var bodies []*ast.FuncDecl
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				bodies = append(bodies, fd)
				exportJudgesRun(pass, fd)
			}
		}
	}
	for _, fd := range bodies {
		if !isTestFile(pass, fileOf(pass, fd)) {
			judgeRunnerVerdicts(pass, fd.Body)
		}
	}
}

// exportJudgesRun marks fd when it returns a Result whose two verdicts it reads.
func exportJudgesRun(pass *analysis.Pass, fd *ast.FuncDecl) {
	fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok {
		return
	}
	for _, u := range collectResultUses(pass, fd.Body).byKey {
		if u.returned && u.leftover && u.timedOut {
			pass.ExportObjectFact(fn, &judgesRunFact{})
			return
		}
	}
}

// fileOf is the file of pass that holds n.
func fileOf(pass *analysis.Pass, n ast.Node) *ast.File {
	for _, f := range pass.Files {
		if f.FileStart <= n.Pos() && n.Pos() <= f.FileEnd {
			return f
		}
	}
	return nil
}

// resultUses is every Result one function uses, in the order first met.
type resultUses struct {
	byKey map[string]*resultUse
	order []string
	// unkeyedCodes are Code reads off an expression with no key (a call): its verdicts cannot
	// be read, so each is reported.
	unkeyedCodes []ast.Node
}

func (r *resultUses) of(key string) *resultUse {
	u, ok := r.byKey[key]
	if !ok {
		u = &resultUse{}
		r.byKey[key] = u
		r.order = append(r.order, key)
	}
	return u
}

// judgeRunnerVerdicts reports each Result in body whose Code is read without both verdicts.
func judgeRunnerVerdicts(pass *analysis.Pass, body *ast.BlockStmt) {
	uses := collectResultUses(pass, body)
	for _, n := range uses.unkeyedCodes {
		pass.Reportf(n.Pos(), runnerVerdictMessage)
	}
	for _, key := range uses.order {
		u := uses.byKey[key]
		if u.code != nil && !u.handedOn && !u.judged && (!u.leftover || !u.timedOut) {
			pass.Reportf(u.code.Pos(), runnerVerdictMessage)
		}
	}
}

// collectResultUses is every use body makes of a Result. It reports nothing.
func collectResultUses(pass *analysis.Pass, body *ast.BlockStmt) *resultUses {
	selected, written := selectorRoles(body)
	uses := &resultUses{byKey: map[string]*resultUse{}}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ReturnStmt:
			markReturned(pass, uses, n)
		case *ast.AssignStmt:
			markJudged(pass, uses, n)
		}
		if expr, ok := n.(ast.Expr); ok && !selected[expr] && !written[expr] {
			markHandedOn(pass, uses, expr)
		}
		return true
	})
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && !written[sel] {
			markField(pass, uses, sel)
		}
		return true
	})
	return uses
}

// markHandedOn records a Result expression used whole (passed, stored, assigned), unless it only
// declares its variable or is returned.
func markHandedOn(pass *analysis.Pass, uses *resultUses, expr ast.Expr) {
	if !isProcResult(pass.TypesInfo.TypeOf(expr)) || isDefinition(pass, expr) {
		return
	}
	if key, keyed := resultKey(pass, expr); keyed && !uses.of(key).returned {
		uses.of(key).handedOn = true
	}
}

// markReturned records each Result ret returns whole: handed on to the caller, which is judged
// where it reads it, and the mark of a function that judges its run.
func markReturned(pass *analysis.Pass, uses *resultUses, ret *ast.ReturnStmt) {
	for _, r := range ret.Results {
		if !isProcResult(pass.TypesInfo.TypeOf(r)) {
			continue
		}
		if key, keyed := resultKey(pass, r); keyed {
			u := uses.of(key)
			u.returned, u.handedOn = true, true
		}
	}
}

// markJudged records each Result as assigns from a call to a function that judges its run.
func markJudged(pass *analysis.Pass, uses *resultUses, as *ast.AssignStmt) {
	if len(as.Rhs) != 1 {
		return
	}
	call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return
	}
	fn := calledFunc(pass, call)
	if fn == nil || !pass.ImportObjectFact(fn, new(judgesRunFact)) {
		return
	}
	for _, lhs := range as.Lhs {
		if !isProcResult(pass.TypesInfo.TypeOf(lhs)) {
			continue
		}
		if key, keyed := resultKey(pass, lhs); keyed {
			uses.of(key).judged = true
		}
	}
}

// markField records a read of a Result's Code or verdict; a Code read off an expression with no
// key (a call) is kept apart, since its verdicts cannot be read.
func markField(pass *analysis.Pass, uses *resultUses, sel *ast.SelectorExpr) {
	if !isProcResult(pass.TypesInfo.TypeOf(sel.X)) {
		return
	}
	key, keyed := resultKey(pass, sel.X)
	if !keyed {
		if sel.Sel.Name == "Code" {
			uses.unkeyedCodes = append(uses.unkeyedCodes, sel)
		}
		return
	}
	u := uses.of(key)
	switch sel.Sel.Name {
	case "Code":
		if u.code == nil {
			u.code = sel
		}
	case "Leftover":
		u.leftover = true
	case "TimedOut":
		u.timedOut = true
	}
}

// selectorRoles is, for body, the expressions that are the operand of a selector (res in
// res.Code) and those an assignment writes (res.Code in res.Code = 2, res in res, err = ...).
func selectorRoles(body *ast.BlockStmt) (selected, written map[ast.Expr]bool) {
	selected, written = map[ast.Expr]bool{}, map[ast.Expr]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			selected[n.X] = true
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				written[lhs] = true
			}
		}
		return true
	})
	return selected, written
}

// resultKey names the Result expr denotes within one function: a variable by its object, a
// selector (s.last) by its text. A call or any other expression has no key.
func resultKey(pass *analysis.Pass, expr ast.Expr) (string, bool) {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		obj := pass.TypesInfo.ObjectOf(e)
		if obj == nil {
			return "", false
		}
		return "var " + obj.Name() + "@" + pass.Fset.Position(obj.Pos()).String(), true
	case *ast.SelectorExpr:
		return "sel " + types.ExprString(e), true
	}
	return "", false
}

// isDefinition is whether expr is an identifier that declares its variable (a parameter, a var
// or := name), which hands nothing on.
func isDefinition(pass *analysis.Pass, expr ast.Expr) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && pass.TypesInfo.Defs[id] != nil
}

// isProcResult is whether t is the qa runner's Result, or a pointer to it.
func isProcResult(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Name() != "Result" {
		return false
	}
	return ownedBy(named.Obj().Pkg().Path(), procPkg)
}
