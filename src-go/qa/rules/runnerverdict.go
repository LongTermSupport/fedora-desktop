package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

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
verdicts, TimedOut and Leftover, and does not return the Result whole to its caller, where the
caller's reads are judged instead. A Result passed to a call or stored does not count: nothing
says the callee judged it, and a Code read in this function is this function's own.

The runner keeps two verdicts beside the child's exit status: TimedOut, that the deadline passed
and the command's process group was killed, and Leftover, that the command ended but a process it
started kept its output open, so the runner killed it ("A caller treats it as a failure of the
command"). Code that reads the status alone takes a run the runner cut short for the command's
own exit: a leftover run that exited 0 passes, and a git that answered 1 before a leftover was
killed reads as "not an ancestor" (issue #718: qa-go-vuln printed GO-VULN-OK for a leftover run
with code 0).

A Result is followed through a local variable, a parameter, or a field or other selector
expression (s.last), within one function declaration and the function literals inside it; each
assignment gives it a new value, so one variable reused for two runs is judged run by run. A
Code read off any other expression (a call, an index, a type assertion, a receive) is always
reported: its verdicts cannot be followed there.

A read inside a loop body is also a read of each later assignment in that body, whose value it
sees on the loop's next turn; a for statement's post clause counts as coming at the end of the
body, where it runs. Not caught: the kit's execx, which reports a leftover as
exec.ErrWaitDelay beside its result (a sibling class, issue #762).

How to fix: before reading res.Code, treat res.TimedOut and res.Leftover as a failure of the
command, an error naming which, never a status; or hand the Result whole to the function that
judges it.`,
	Run:        perPass(runRunnerVerdictDropped),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(judgesRunFact)},
}

// resultUse is what one function does with one Result: where it first reads Code, whether it
// reads each verdict, returns it whole, or got it from a function that judged it.
type resultUse struct {
	code               ast.Node
	leftover, timedOut bool
	returned           bool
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
	// assigned is, for each Result's base key, the start of every assignment that gives it a
	// new value, in source order: one variable reused for two runs is two Results.
	assigned map[string][]token.Pos
	// loops are the repeated parts of the function's for and range statements (a for
	// statement's condition, post clause and body), as [start, end) spans.
	loops [][2]token.Pos
	// moved places each for statement's post clause at the end of its loop's body, where it
	// runs, though it comes before the body in the source.
	moved map[token.Pos]token.Pos
}

// assignedAt is where the assignment starting at pos takes effect: pos, or the end of its
// loop's body for a post clause.
func (r *resultUses) assignedAt(pos token.Pos) token.Pos {
	if at, ok := r.moved[pos]; ok {
		return at
	}
	return pos
}

// key names the Result expr denotes at its place in the function: its base key and the latest
// assignment to it that starts before expr. A call or any other expression has no key.
func (r *resultUses) key(pass *analysis.Pass, expr ast.Expr) (string, bool) {
	base, keyed := resultKey(pass, expr)
	if !keyed {
		return "", false
	}
	return r.keyAt(base, expr.Pos()), true
}

// keyAt is the key of base's value at pos: the latest assignment to it that starts before pos.
func (r *resultUses) keyAt(base string, pos token.Pos) string {
	var since token.Pos
	for _, at := range r.assigned[base] {
		if at > pos {
			break
		}
		since = at
	}
	return fmt.Sprintf("%s#%d", base, since)
}

// keys names every Result a read of expr can see: the one keyAt gives in source order, and, for
// each loop body holding expr, every later assignment in that body, whose value the read sees on
// the loop's next turn. A Code or verdict read is a read of each.
func (r *resultUses) keys(pass *analysis.Pass, expr ast.Expr) ([]string, bool) {
	base, keyed := resultKey(pass, expr)
	if !keyed {
		return nil, false
	}
	all := []string{r.keyAt(base, expr.Pos())}
	for _, at := range r.assigned[base] {
		if at > expr.Pos() && r.sameLoop(expr.Pos(), at) {
			all = append(all, fmt.Sprintf("%s#%d", base, at))
		}
	}
	return all, true
}

// sameLoop is whether one loop body holds both positions.
func (r *resultUses) sameLoop(a, b token.Pos) bool {
	for _, span := range r.loops {
		if span[0] <= a && a < span[1] && span[0] <= b && b < span[1] {
			return true
		}
	}
	return false
}

// recordAssignments fills uses.assigned from every assignment and var declaration in body that
// gives a Result a value.
func recordAssignments(pass *analysis.Pass, uses *resultUses, body *ast.BlockStmt) {
	record := func(at token.Pos, targets []ast.Expr) {
		for _, t := range targets {
			if !isProcResult(pass.TypesInfo.TypeOf(t)) {
				continue
			}
			if base, keyed := resultKey(pass, t); keyed {
				uses.assigned[base] = append(uses.assigned[base], at)
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			record(uses.assignedAt(n.Pos()), n.Lhs)
		case *ast.ValueSpec:
			targets := make([]ast.Expr, len(n.Names))
			for i, name := range n.Names {
				targets[i] = name
			}
			record(n.Pos(), targets)
		case *ast.ForStmt:
			recordFor(uses, n)
		case *ast.RangeStmt:
			uses.loops = append(uses.loops, [2]token.Pos{n.Body.Pos(), n.Body.End()})
		}
		return true
	})
	for _, at := range uses.assigned {
		slices.Sort(at)
	}
}

// recordFor records loop's repeated part and moves its post clause to the end of its body.
// ast.Inspect meets a for statement before its post clause, so the move is known in time.
func recordFor(uses *resultUses, loop *ast.ForStmt) {
	start := loop.Body.Pos()
	if loop.Cond != nil {
		start = loop.Cond.Pos()
	}
	uses.loops = append(uses.loops, [2]token.Pos{start, loop.Body.End()})
	if loop.Post != nil {
		uses.moved[loop.Post.Pos()] = loop.Body.Rbrace
	}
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
	// One read in a loop can be the first Code read of several Results: it is reported once.
	reported := map[ast.Node]bool{}
	for _, key := range uses.order {
		u := uses.byKey[key]
		if u.code != nil && !reported[u.code] && !u.returned && !u.judged && (!u.leftover || !u.timedOut) {
			reported[u.code] = true
			pass.Reportf(u.code.Pos(), runnerVerdictMessage)
		}
	}
}

// collectResultUses is every use body makes of a Result. It reports nothing.
func collectResultUses(pass *analysis.Pass, body *ast.BlockStmt) *resultUses {
	written := writtenExprs(body)
	uses := &resultUses{
		byKey:    map[string]*resultUse{},
		assigned: map[string][]token.Pos{},
		moved:    map[token.Pos]token.Pos{},
	}
	recordAssignments(pass, uses, body)
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ReturnStmt:
			markReturned(pass, uses, n)
		case *ast.AssignStmt:
			markJudged(pass, uses, n)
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

// markReturned records each Result ret returns whole: handed on to the caller, which is judged
// where it reads it, and the mark of a function that judges its run. A Result passed to a call
// or stored is not handed on: nothing says the callee judged it, and a Code read here is this
// function's own.
func markReturned(pass *analysis.Pass, uses *resultUses, ret *ast.ReturnStmt) {
	for _, r := range ret.Results {
		if !isProcResult(pass.TypesInfo.TypeOf(r)) {
			continue
		}
		if key, keyed := uses.key(pass, r); keyed {
			uses.of(key).returned = true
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
	at := uses.assignedAt(as.Pos())
	for _, lhs := range as.Lhs {
		if !isProcResult(pass.TypesInfo.TypeOf(lhs)) {
			continue
		}
		if base, keyed := resultKey(pass, lhs); keyed {
			uses.of(uses.keyAt(base, at)).judged = true
		}
	}
}

// markField records a read of a Result's Code or verdict; a Code read off an expression with no
// key (a call) is kept apart, since its verdicts cannot be read.
func markField(pass *analysis.Pass, uses *resultUses, sel *ast.SelectorExpr) {
	if !isProcResult(pass.TypesInfo.TypeOf(sel.X)) {
		return
	}
	keys, keyed := uses.keys(pass, sel.X)
	if !keyed {
		if sel.Sel.Name == "Code" {
			uses.unkeyedCodes = append(uses.unkeyedCodes, sel)
		}
		return
	}
	for _, key := range keys {
		markRead(uses.of(key), sel)
	}
}

// markRead records sel, a read of Code or of a verdict, on the Result u.
func markRead(u *resultUse, sel *ast.SelectorExpr) {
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

// writtenExprs is, for body, the expressions an assignment writes (res.Code in res.Code = 2),
// which read nothing of a run.
func writtenExprs(body *ast.BlockStmt) map[ast.Expr]bool {
	written := map[ast.Expr]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			for _, lhs := range as.Lhs {
				written[lhs] = true
			}
		}
		return true
	})
	return written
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
