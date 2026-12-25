package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

const runnerVerdictMessage = "a run's exit status read without both runner verdicts: a run the runner cut short (TimedOut, Leftover) is taken for the command's own exit (project_runner_verdict_dropped); treat res.TimedOut and res.Leftover as a failure of the command before reading res.Code"

// RunnerVerdictDropped flags an exit status of the qa runner read without its two verdicts.
var RunnerVerdictDropped = &analysis.Analyzer{
	Name: "project_runner_verdict_dropped",
	Doc: `project_runner_verdict_dropped flags, outside test files, a read of the Code of a qa runner
Result (qa/internal/proc, or the kit's qakit/proc) in a function that does not also read both of
that Result's runner verdicts, TimedOut and Leftover, or ask the kit's CutShort first. Returning
the Result whole moves only the caller's reads to the caller: a Code read in this function, before the return, is still this function's own. A Result
passed to a call or stored does not count either: nothing says the callee judged it.

The runner keeps two verdicts beside the child's exit status: TimedOut, that the deadline passed
and the command's process group was killed, and Leftover, that the command ended but a process it
started kept its output open, so the runner killed it ("A caller treats it as a failure of the
command"). Code that reads the status alone takes a run the runner cut short for the command's
own exit: a leftover run that exited 0 passes, and a git that answered 1 before a leftover was
killed reads as "not an ancestor" (issue #718: qa-go-vuln printed GO-VULN-OK for a leftover run
with code 0).

A Result is followed through a local variable, a parameter, or a field or other selector
expression (s.last), within one function declaration and the function literals inside it; a
field promoted from an embedded Result (s.Code of struct{ proc.Result }) is a read of the
embedded field (s.Result). Each assignment gives it a new value, so one variable reused for two
runs is judged run by run. A
Code read off any other expression (a call, an index, a type assertion, a receive) is always
reported: its verdicts cannot be followed there.

A read inside a loop body is also a read of each later assignment in that body, whose value it
sees on the loop's next turn; a for statement's post clause counts as coming at the end of the
body, where it runs.

The kit's CutShort answers for both verdicts, and counts only where it decides: a Code read is
judged when it is reached only after CutShort answered nil for that run, as after
"if err := res.CutShort(); err != nil { return err }". An answer thrown away, printed, taken from
another run or asked too late is reported. A function that returns the Result only with its answer
(after such a check, or "return res, res.CutShort()") has judged it for its callers.

Not caught: the kit's execx, which reports a leftover as exec.ErrWaitDelay beside its result
(a sibling class, issue #762); runs assigned on two branches of an if or switch, judged by
source order, so a verdict read on one branch counts for the run assigned on the last; and a
verdict read that decides nothing (_ = res.TimedOut), since a read counts wherever it is. A copy
of a judged Result into another variable is reported, though the copy carries its verdicts.

How to fix: before reading res.Code, treat res.TimedOut and res.Leftover as a failure of the
command, an error naming which (the kit's res.CutShort() is that error), never a status; or hand
the Result whole to the function that judges it.`,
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

// exportJudgesRun marks fd when it returns a Result whose two verdicts it reads, or hands one on
// only with CutShort's answer.
func exportJudgesRun(pass *analysis.Pass, fd *ast.FuncDecl) {
	fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok {
		return
	}
	uses := collectResultUses(pass, fd.Body)
	judges := handsOnAsked(pass, uses, fd)
	for _, u := range uses.byKey {
		judges = judges || (u.returned && u.leftover && u.timedOut)
	}
	if judges {
		pass.ExportObjectFact(fn, &judgesRunFact{})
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
	// spans are the parts of the function reached only after a CutShort answered nil.
	spans []cutShortSpan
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
	return resultKeyAt(base, since)
}

// resultKeyAt is the key of the value base is given by the assignment at pos.
func resultKeyAt(base string, pos token.Pos) string { return fmt.Sprintf("%s#%d", base, pos) }

// keysAt names every Result a read of base at pos can see: the one keyAt gives in source order,
// and, for each loop body holding pos, every later assignment in that body, whose value the read
// sees on the loop's next turn. A Code or verdict read is a read of each.
func (r *resultUses) keysAt(base string, pos token.Pos) []string {
	all := []string{r.keyAt(base, pos)}
	for _, at := range r.assigned[base] {
		if at > pos && r.sameLoop(pos, at) {
			all = append(all, resultKeyAt(base, at))
		}
	}
	return all
}

// fieldOperand is the Result whose field sel reads: its base key, whether it has one, and
// whether sel reads a Result's field at all. A field promoted from an embedded Result (s.Code of
// struct{ proc.Result }) is a read of the embedded field (s.Result).
func fieldOperand(pass *analysis.Pass, sel *ast.SelectorExpr) (base string, keyed, ok bool) {
	if isProcResult(pass.TypesInfo.TypeOf(sel.X)) {
		base, keyed = resultKey(pass, sel.X)
		return base, keyed, true
	}
	path, promoted := promotedResultPath(pass, sel)
	if !promoted {
		return "", false, false
	}
	switch ast.Unparen(sel.X).(type) {
	case *ast.Ident, *ast.SelectorExpr:
		return "sel " + types.ExprString(sel.X) + path, true, true
	}
	return "", false, true
}

// promotedResultPath is, for a field sel reads through embedded fields, the path of those fields
// (".Result"), when the last of them is a proc.Result.
func promotedResultPath(pass *analysis.Pass, sel *ast.SelectorExpr) (string, bool) {
	s := pass.TypesInfo.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal || len(s.Index()) < 2 {
		return "", false
	}
	t, path := s.Recv(), ""
	for _, i := range s.Index()[:len(s.Index())-1] {
		if p, isPtr := t.Underlying().(*types.Pointer); isPtr {
			t = p.Elem()
		}
		st, isStruct := t.Underlying().(*types.Struct)
		if !isStruct {
			return "", false
		}
		path += "." + st.Field(i).Name()
		t = st.Field(i).Type()
	}
	return path, isProcResult(t)
}

// sameLoop is whether one loop body holds both positions.
func (r *resultUses) sameLoop(a, b token.Pos) bool {
	for _, span := range r.loops {
		if inSpan(span, a) && inSpan(span, b) {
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
		if u.code != nil && !reported[u.code] && !u.judged && (!u.leftover || !u.timedOut) {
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
		spans:    cutShortSpans(pass, body),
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
	base, keyed, ok := fieldOperand(pass, sel)
	if !ok {
		return
	}
	if !keyed {
		if sel.Sel.Name == "Code" {
			uses.unkeyedCodes = append(uses.unkeyedCodes, sel)
		}
		return
	}
	for _, key := range uses.keysAt(base, sel.X.Pos()) {
		if sel.Sel.Name == "Code" && uses.notCutShort(base, key, sel.X.Pos()) {
			continue
		}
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
