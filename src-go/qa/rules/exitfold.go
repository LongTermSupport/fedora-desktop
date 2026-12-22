package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// ExitFoldedToAbsence flags a probe whose every non-zero exit is read as the negative answer.
var ExitFoldedToAbsence = &analysis.Analyzer{
	Name: "project_exit_folded_to_absence",
	Doc: `project_exit_folded_to_absence flags, outside test files, a test of "any non-zero exit"
(execx.ExitedNonZero(err), or X.Code != 0, X.Code > 0, X.Code >= 1 on an ExitError or a Result,
ExitCode alike) whose non-zero path gives the negative answer instead of a failure: it says a
thing is absent, not installed, not running or skipped, or it ends in continue, break, a bare
return, or a return whose error is nil and whose values are not a stated default (a constant
that is not false, 0 or ""). The non-zero path is the body of an if or a switch case whose
condition holds the test (through && and ||), and, for a negated test (!ExitedNonZero(err), or
X.Code == 0, alone or in an &&), the else block, or the statements after the if when its body
ends in a return, a continue or a break, or, for X.Code == 0 with neither, the fall-through
when the body sets a variable declared before it. The bare form is flagged too: err != nil,
err from a call returning a Result beside an error, whose branch says a thing is absent, does
not return a non-nil error and gives err to no test of its kind (ExitedNonZero, Is..., As).

A probe read from its exit status alone takes "could not say" for "not there" when the command
that carries it (sudo, a login shell, the probe itself on a usage error) can fail with the same
status (issue #719: sysupdate's userTool ran command -v through sudo -u and bash -lc, and any
non-zero exit, sudo's own included, printed "not installed, skipping").

Not reported: a path that returns a non-nil error; a condition that also reads the probe's
Stderr; a path, with no claim of absence, that hands an error or the probe's result to a call
or a return (it reports the exit). Not caught: one exact code (Code == 1) shared with the
carrier's failures, which needs the program's exit table; a test outside an if or a switch case
(a returned or assigned boolean); a tagged switch on the code; a path that hands the error to a
call that does not report it.

How to fix: make the probe's answer a status no carrier produces (command -v x || exit 3), or
read it with a second test the carrier cannot pass (the tool prints nothing on a plain no, so
stderr is empty), and return any other exit as an error with its stderr.`,
	Run:        perPass(runExitFoldedToAbsence),
	ResultType: noResultType,
}

// exitAbsenceWords are the words of a message that says a probe found nothing.
var exitAbsenceWords = regexp.MustCompile(`(?i)\b(not running|not active|skipping|skipped|skip)\b`)

func runExitFoldedToAbsence(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		j := exitJudge{pass: pass, runErrs: runErrsOf(pass, f)}
		ast.Inspect(f, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.BlockStmt:
				j.block(s.List)
			case *ast.CaseClause:
				j.block(s.Body)
			case *ast.CommClause:
				j.block(s.Body)
			case *ast.SwitchStmt:
				j.switchCases(s)
			}
			return true
		})
	}
}

type exitJudge struct {
	pass    *analysis.Pass
	runErrs map[types.Object]bool
}

// block judges each if of stmts with the statements that follow it.
func (j exitJudge) block(stmts []ast.Stmt) {
	for i, s := range stmts {
		if ifs, ok := s.(*ast.IfStmt); ok {
			j.ifStmt(ifs, stmts[i+1:])
		}
	}
}

func (j exitJudge) ifStmt(ifs *ast.IfStmt, rest []ast.Stmt) {
	if elseIf, ok := ifs.Else.(*ast.IfStmt); ok {
		j.ifStmt(elseIf, nil)
	}
	if j.readsStderr(ifs.Cond) {
		return
	}
	if j.positiveNonZero(ifs.Cond) {
		j.path(ifs.Cond, ifs.Body.List, false)
		return
	}
	j.bareRunErr(ifs.Cond, ifs.Body.List)
	success, negated := j.negatedNonZero(ifs.Cond)
	if !negated {
		return
	}
	switch els := ifs.Else.(type) {
	case *ast.BlockStmt:
		j.path(ifs.Cond, els.List, false)
	case *ast.IfStmt:
		j.path(ifs.Cond, []ast.Stmt{els}, false)
	default:
		switch {
		case ends(ifs.Body.List):
			j.path(ifs.Cond, rest, false)
		case success && j.setsOuter(ifs):
			j.path(ifs.Cond, nil, true)
		}
	}
}

// setsOuter is whether the body of ifs assigns (=) a variable declared before it: the answer
// set on success alone, so every other exit leaves the value it had.
func (j exitJudge) setsOuter(ifs *ast.IfStmt) bool {
	found := false
	ast.Inspect(ifs.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if found || !ok || as.Tok != token.ASSIGN {
			return !found
		}
		found = slices.ContainsFunc(as.Lhs, func(l ast.Expr) bool {
			id, isID := l.(*ast.Ident)
			if !isID {
				return false
			}
			obj := j.pass.TypesInfo.Uses[id]
			return obj != nil && obj.Pos() < ifs.Pos()
		})
		return !found
	})
	return found
}

// switchCases judges each case of a tagless switch whose expression is a non-zero test.
func (j exitJudge) switchCases(sw *ast.SwitchStmt) {
	if sw.Tag != nil {
		return
	}
	for _, c := range sw.Body.List {
		cc, ok := c.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, e := range cc.List {
			if !j.readsStderr(e) && j.positiveNonZero(e) {
				j.path(e, cc.Body, false)
				break
			}
			j.bareRunErr(e, cc.Body)
		}
	}
}

// path reports at cond when the non-zero path gives the negative answer. fallThrough is the
// empty path of a success test with no other branch.
func (j exitJudge) path(cond ast.Expr, stmts []ast.Stmt, fallThrough bool) {
	if fallThrough || j.answersNegative(stmts) {
		j.report(cond)
	}
}

// report reports the fold at cond.
func (j exitJudge) report(cond ast.Expr) {
	j.pass.Reportf(cond.Pos(), "a non-zero exit is read as the negative answer, but the command carrying the probe can fail with the same status; give the probe an answer no carrier produces (a distinct code, its stderr) and return any other exit as an error (project_exit_folded_to_absence)")
}

// answersNegative is whether stmts, a non-zero path, end in a negative answer and not a failure.
func (j exitJudge) answersNegative(stmts []ast.Stmt) bool {
	end := firstEnd(stmts)
	if ret, ok := end.(*ast.ReturnStmt); ok && (j.returnsError(ret) || j.statedDefault(ret)) {
		return false
	}
	if j.claimsNothingThere(stmts) {
		return true
	}
	if j.handsOn(stmts) {
		return false
	}
	switch e := end.(type) {
	case *ast.BranchStmt:
		return e.Tok == token.CONTINUE || e.Tok == token.BREAK
	case *ast.ReturnStmt:
		return true
	}
	return false
}

// firstEnd is the first statement of stmts, at their own level, that leaves them.
func firstEnd(stmts []ast.Stmt) ast.Stmt {
	for _, s := range stmts {
		switch s.(type) {
		case *ast.ReturnStmt, *ast.BranchStmt:
			return s
		}
	}
	return nil
}

// ends is whether stmts end in a return, a continue, a break or a goto.
func ends(stmts []ast.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch stmts[len(stmts)-1].(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	}
	return false
}

// returnsError is whether ret returns an error value that is not nil.
func (j exitJudge) returnsError(ret *ast.ReturnStmt) bool {
	for _, r := range ret.Results {
		if isNilIdent(r) {
			continue
		}
		if t := j.pass.TypesInfo.TypeOf(r); t != nil && types.Implements(t, errorInterface()) {
			return true
		}
	}
	return false
}

// statedDefault is whether every value ret returns, but a nil error, is a constant that is
// not false, 0 or "".
func (j exitJudge) statedDefault(ret *ast.ReturnStmt) bool {
	seen := false
	for _, r := range ret.Results {
		if isNilIdent(r) {
			continue
		}
		tv, ok := j.pass.TypesInfo.Types[r]
		if !ok || tv.Value == nil {
			return false
		}
		switch tv.Value.Kind() {
		case constant.Bool:
			if !constant.BoolVal(tv.Value) {
				return false
			}
		case constant.String:
			if constant.StringVal(tv.Value) == "" {
				return false
			}
		case constant.Int, constant.Float:
			if constant.Sign(tv.Value) == 0 {
				return false
			}
		case constant.Unknown, constant.Complex:
			return false
		}
		seen = true
	}
	return seen
}

// claimsNothingThere is whether a string constant in stmts says a thing is absent or skipped.
func (j exitJudge) claimsNothingThere(stmts []ast.Stmt) bool {
	found := false
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			expr, ok := n.(ast.Expr)
			if found || !ok {
				return !found
			}
			if tv, has := j.pass.TypesInfo.Types[expr]; has && tv.Value != nil && tv.Value.Kind() == constant.String {
				text := constant.StringVal(tv.Value)
				found = absenceWords.MatchString(text) || exitAbsenceWords.MatchString(text)
				return false
			}
			return true
		})
	}
	return found
}

// handsOn is whether stmts give an error, or a command's result, to a call or a return before
// any assignment to it in stmts: the exit is reported, not answered.
func (j exitJudge) handsOn(stmts []ast.Stmt) bool {
	assigned := j.firstAssignments(stmts)
	handed := func(e ast.Expr) bool {
		found := false
		ast.Inspect(e, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if found || !ok {
				return !found
			}
			obj := j.pass.TypesInfo.Uses[id]
			if obj == nil || !j.reportable(obj.Type()) {
				return true
			}
			p, had := assigned[obj]
			found = !had || id.Pos() < p
			return !found
		})
		return found
	}
	found := false
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			var given []ast.Expr
			switch x := n.(type) {
			case *ast.CallExpr:
				given = x.Args
			case *ast.ReturnStmt:
				given = x.Results
			}
			found = found || slices.ContainsFunc(given, handed)
			return !found
		})
	}
	return found
}

// firstAssignments is, for each variable assigned in stmts, the position of its first assignment.
func (j exitJudge) firstAssignments(stmts []ast.Stmt) map[types.Object]token.Pos {
	assigned := map[types.Object]token.Pos{}
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, l := range as.Lhs {
				j.noteAssignment(assigned, l, as.Pos())
			}
			return true
		})
	}
	return assigned
}

// noteAssignment records at in assigned when lhs is a variable not yet seen assigned earlier.
func (j exitJudge) noteAssignment(assigned map[types.Object]token.Pos, lhs ast.Expr, at token.Pos) {
	id, isID := lhs.(*ast.Ident)
	if !isID {
		return
	}
	obj := j.pass.TypesInfo.ObjectOf(id)
	if obj == nil {
		return
	}
	if p, had := assigned[obj]; !had || at < p {
		assigned[obj] = at
	}
}

// reportable is whether a value of t carries a command's failure: an error, an ExitError or
// a Result.
func (j exitJudge) reportable(t types.Type) bool {
	if types.Implements(t, errorInterface()) {
		return true
	}
	return exitTypeName(t) != ""
}

// exitTypeName is the name of t (through a pointer) when it is ExitError or Result.
func exitTypeName(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return ""
	}
	if name := named.Obj().Name(); name == "ExitError" || name == "Result" {
		return name
	}
	return ""
}

// readsStderr is whether e reads a Stderr field.
func (j exitJudge) readsStderr(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Stderr" {
			found = true
		}
		return !found
	})
	return found
}

// positiveNonZero is whether cond holds a non-zero test, through && and || but not under !.
func (j exitJudge) positiveNonZero(cond ast.Expr) bool {
	if b, ok := ast.Unparen(cond).(*ast.BinaryExpr); ok && (b.Op == token.LAND || b.Op == token.LOR) {
		return j.positiveNonZero(b.X) || j.positiveNonZero(b.Y)
	}
	return j.nonZeroTest(cond)
}

// positiveRunErr is whether cond holds err != nil, through && and ||, for an error a command run
// returned: every exit, and every failure to run, takes that branch.
func (j exitJudge) positiveRunErr(cond ast.Expr) types.Object {
	b, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok {
		return nil
	}
	if b.Op == token.LAND || b.Op == token.LOR {
		if obj := j.positiveRunErr(b.X); obj != nil {
			return obj
		}
		return j.positiveRunErr(b.Y)
	}
	id, isID := ast.Unparen(b.X).(*ast.Ident)
	if b.Op != token.NEQ || !isID || !isNilIdent(b.Y) {
		return nil
	}
	if obj := j.pass.TypesInfo.Uses[id]; obj != nil && j.runErrs[obj] {
		return obj
	}
	return nil
}

// bareRunErr judges a branch taken on a command run's bare error: it reads every exit as the
// answer when it says a thing is absent, does not tell the error's kinds apart and does not end
// in a failure. A branch that tells them apart is left to the tests inside it.
func (j exitJudge) bareRunErr(cond ast.Expr, stmts []ast.Stmt) {
	errVar := j.positiveRunErr(cond)
	if errVar == nil || j.readsStderr(cond) || j.tellsApart(stmts, errVar) || !j.claimsNothingThere(stmts) {
		return
	}
	if ret, ok := firstEnd(stmts).(*ast.ReturnStmt); ok && j.returnsError(ret) {
		return
	}
	j.report(cond)
}

// tellsApart is whether stmts give errVar to a test of its kind (ExitedNonZero, a function
// named Is..., As or AsType, Absent).
func (j exitJudge) tellsApart(stmts []ast.Stmt, errVar types.Object) bool {
	found := false
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if found || !ok {
				return !found
			}
			name := namedCallee(call)
			if name != "ExitedNonZero" && name != "Absent" && name != "As" && name != "AsType" && !strings.HasPrefix(name, "Is") {
				return true
			}
			found = slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
				id, isID := ast.Unparen(a).(*ast.Ident)
				return isID && j.pass.TypesInfo.Uses[id] == errVar
			})
			return !found
		})
	}
	return found
}

// runErrsOf is every error variable of f assigned from a call that returns a command's
// Result beside an error.
func runErrsOf(pass *analysis.Pass, f *ast.File) map[types.Object]bool {
	out := map[types.Object]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || len(as.Lhs) < 2 {
			return true
		}
		tuple, isTuple := pass.TypesInfo.TypeOf(as.Rhs[0]).(*types.Tuple)
		if !isTuple || !slices.ContainsFunc(tupleTypes(tuple), func(t types.Type) bool { return exitTypeName(t) == "Result" }) {
			return true
		}
		if id, isID := as.Lhs[len(as.Lhs)-1].(*ast.Ident); isID {
			if obj := pass.TypesInfo.ObjectOf(id); obj != nil && types.Implements(obj.Type(), errorInterface()) {
				out[obj] = true
			}
		}
		return true
	})
	return out
}

// tupleTypes is the types of a tuple's members.
func tupleTypes(t *types.Tuple) []types.Type {
	out := make([]types.Type, 0, t.Len())
	for v := range t.Variables() {
		out = append(out, v.Type())
	}
	return out
}

// negatedNonZero is whether cond, or one of its && conjuncts, is false on every non-zero exit:
// !ExitedNonZero(x), or a success test X.Code == 0 (success is then true).
func (j exitJudge) negatedNonZero(cond ast.Expr) (success, negated bool) {
	e := ast.Unparen(cond)
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.LAND {
		sx, nx := j.negatedNonZero(b.X)
		sy, ny := j.negatedNonZero(b.Y)
		return sx || sy, nx || ny
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.NOT && j.nonZeroTest(u.X) {
		return false, true
	}
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.EQL {
		if (j.isExitCode(b.X) && j.isInt(b.Y, 0)) || (j.isInt(b.X, 0) && j.isExitCode(b.Y)) {
			return true, true
		}
	}
	return false, false
}

// nonZeroTest is whether e is execx.ExitedNonZero(x), or X.Code != 0, > 0, >= 1 (either way
// round).
func (j exitJudge) nonZeroTest(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.CallExpr:
		f := calledFunc(j.pass, x)
		return f != nil && f.Name() == "ExitedNonZero" && f.Pkg() != nil && f.Pkg().Name() == "execx"
	case *ast.BinaryExpr:
		switch {
		case j.isExitCode(x.X):
			return (x.Op == token.NEQ || x.Op == token.GTR) && j.isInt(x.Y, 0) || x.Op == token.GEQ && j.isInt(x.Y, 1)
		case j.isExitCode(x.Y):
			return (x.Op == token.NEQ || x.Op == token.LSS) && j.isInt(x.X, 0) || x.Op == token.LEQ && j.isInt(x.X, 1)
		}
	}
	return false
}

// isExitCode is whether e is the Code or ExitCode field of an ExitError or a Result.
func (j exitJudge) isExitCode(e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Code" && sel.Sel.Name != "ExitCode") {
		return false
	}
	t := j.pass.TypesInfo.TypeOf(sel.X)
	return t != nil && exitTypeName(t) != ""
}

// isInt is whether e is the integer constant n.
func (j exitJudge) isInt(e ast.Expr, n int64) bool {
	tv, ok := j.pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return false
	}
	v, exact := constant.Int64Val(tv.Value)
	return exact && v == n
}
