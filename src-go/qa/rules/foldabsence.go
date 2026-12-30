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

// ErrorFoldedToAbsence flags a failure branch that says "not there" for every error.
var ErrorFoldedToAbsence = &analysis.Analyzer{
	Name: "project_error_folded_to_absence",
	Doc: `project_error_folded_to_absence flags, outside test files, an if whose condition is
err != nil, alone or joined with other tests, and whose body says a thing is absent (a string constant or format with words such as
"not there", "is missing", "does not exist", "no longer exists", "not found", "no such", "gone",
"has no", "no transcript", or an error value named for absence such as ErrNoTranscript or
ErrCheckoutGone) while the body never examines err: no errors.Is, errors.As, os.IsNotExist,
Is*/Absent function, type assertion or comparison with a value.

A call that can fail in more than one way (the path is not there; it could not be looked at; the
file could not be read; the answer is malformed) has one failure branch, and a branch that says
"not there" there says it for every error, whether or not the cause is printed beside the claim
(Plan 00266, conversation: transcript.For's unreadable transcript was reported as an absent one, so
RepairLauncher could take the other launcher's). The caller that folds the errors into one is where
the distinction is lost, whatever the callee returned.

The failure branch is the body of err != nil, or the else block of err == nil, each alone or joined
with other tests by && and ||. A joined condition is not flagged when it lets only one kind of the
error into that branch (err != nil && errors.Is(err, X)), or when an earlier if of the same block
has left with every other kind since the error was last set.

Not caught: a test for nil held in a variable; a kind told apart that does not itself mean absence
(!errors.Is(err, ErrBusy) returned, then "not there" said for ErrBusy); a branch whose message holds no absence word (a silent return false or nil); a message
built by a function from the error; a claim made after the if; a switch on the error; an err
examined to pick one type while the rest still folds. Not reported: os/exec.LookPath called with a
constant name that holds no "/": its only errors are ErrNotFound and ErrDot, and both mean the
program cannot be run from PATH, so "not installed" is the whole truth. A LookPath through a field
or a variable, or with a name that may hold a "/" (a stat failure), is reported (execx's
IsNotInstalled is the precedent: only ErrNotFound means not installed).

How to fix: tell absence from a failure where the claim is made (errors.Is(err, fs.ErrNotExist),
fsx.Absent(err), or the callee's own sentinel such as transcript.ErrAbsent) and say the failure as
a failure, wrapped with its cause.`,
	Run:        perPass(runErrorFoldedToAbsence),
	ResultType: noResultType,
}

// absenceWords are the words of a message that says a thing is absent.
var absenceWords = regexp.MustCompile(`(?i)\b(not there|is missing|are missing|missing|does not exist|doesn'?t exist|no longer exists?|not found|no transcript|has no|have no|no such|gone|absent|not present|not installed|not recorded|nonexistent)\b|\bno %[sqv]`)

// absenceNames are the words in the name of an error value that stands for absence.
var absenceNames = regexp.MustCompile(`(?i)absent|notexist|missing|notfound|gone|notthere|notrecorded|notranscript|norecord|nosuch`)

type errAssign struct {
	pos  token.Pos
	call *ast.CallExpr
}

func runErrorFoldedToAbsence(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		assigns := errAssigns(pass, f)
		before := earlierStmts(f)
		shared := setElsewhere(pass, f)
		ast.Inspect(f, func(n ast.Node) bool {
			ifs, ok := n.(*ast.IfStmt)
			if !ok {
				return true
			}
			errVar, failed := failureBranch(pass, ifs, before[ifs], shared)
			if errVar == nil || fromBareLookPath(pass, assigns[errVar], ifs.Cond.Pos()) {
				return true
			}
			if !claimsAbsence(pass, failed) {
				return true
			}
			if examinesErr(pass, failed, errVar) && !newFolder(pass, failed, errVar).foldsRemainder(failed.List) {
				return true
			}
			pass.Reportf(ifs.Cond.Pos(), "error is read as absence: this branch says a thing is not there for every error of the call; tell absence from a failure (errors.Is(err, fs.ErrNotExist), fsx.Absent, the callee's sentinel) and say the failure with its cause (project_error_folded_to_absence)")
			return true
		})
	}
}

// failureBranch is the error variable an if tests, and the branch that runs when it failed: the
// body for err != nil and the else block for err == nil, each alone or joined with other tests by
// && and ||. A joined test that lets only one kind of the error into that branch has no failure
// branch, nor has one that follows a statement which left with every other kind (toldBefore);
// neither is read from the earlier statements for a variable in shared (setElsewhere).
func failureBranch(pass *analysis.Pass, ifs *ast.IfStmt, earlier []ast.Stmt, shared map[types.Object]bool) (types.Object, *ast.BlockStmt) {
	if errVar, failed := nilTestBranch(pass, ifs, ifs.Cond); errVar != nil {
		return errVar, failed
	}
	for _, term := range joinedTerms(ifs.Cond) {
		errVar, failed := nilTestBranch(pass, ifs, term)
		if errVar == nil {
			continue
		}
		var since []ast.Stmt
		if !shared[errVar] {
			since = sinceAssigned(pass, earlier, errVar)
		}
		known := &ast.BlockStmt{List: since}
		if ifs.Init != nil {
			known.List = append(slices.Clone(since), ifs.Init)
		}
		f := newFolder(pass, known, errVar)
		if f.tells(ifs.Cond, failed == ifs.Body) || f.toldBefore(since) {
			return nil, nil
		}
		return errVar, failed
	}
	return nil, nil
}

// joinedTerms is the tests && and || join in e, in groups too.
func joinedTerms(e ast.Expr) []ast.Expr {
	bin, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || (bin.Op != token.LAND && bin.Op != token.LOR) {
		return []ast.Expr{e}
	}
	return append(joinedTerms(bin.X), joinedTerms(bin.Y)...)
}

// setElsewhere is the variables of f that a statement may set without assigning them in sight:
// their address is taken, or a function literal they are declared outside of assigns them. A
// deferred literal runs after every claim, so it does not count.
func setElsewhere(pass *analysis.Pass, f *ast.File) map[types.Object]bool {
	out := map[types.Object]bool{}
	deferred := map[*ast.FuncLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.DeferStmt:
			if lit, ok := n.Call.Fun.(*ast.FuncLit); ok {
				deferred[lit] = true
			}
		case *ast.UnaryExpr:
			if id, ok := ast.Unparen(n.X).(*ast.Ident); ok && n.Op == token.AND {
				out[pass.TypesInfo.Uses[id]] = true
			}
		case *ast.FuncLit:
			if !deferred[n] {
				noteOuterAssigns(pass, n, out)
			}
		}
		return true
	})
	return out
}

// noteOuterAssigns adds to out the variables lit assigns that are declared outside it.
func noteOuterAssigns(pass *analysis.Pass, lit *ast.FuncLit, out map[types.Object]bool) {
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range as.Lhs {
			id, isIdent := lhs.(*ast.Ident)
			if !isIdent {
				continue
			}
			if obj := pass.TypesInfo.Uses[id]; obj != nil && (obj.Pos() < lit.Pos() || obj.Pos() > lit.End()) {
				out[obj] = true
			}
		}
		return true
	})
}

// sinceAssigned is the statements of earlier from the last one that assigns errVar.
func sinceAssigned(pass *analysis.Pass, earlier []ast.Stmt, errVar types.Object) []ast.Stmt {
	for i, s := range slices.Backward(earlier) {
		if assignsErrVar(pass, s, errVar) {
			return earlier[i:]
		}
	}
	return earlier
}

// earlierStmts maps each if of f to the statements before it in its block or case.
func earlierStmts(f *ast.File) map[*ast.IfStmt][]ast.Stmt {
	out := map[*ast.IfStmt][]ast.Stmt{}
	ast.Inspect(f, func(n ast.Node) bool {
		var list []ast.Stmt
		switch b := n.(type) {
		case *ast.BlockStmt:
			list = b.List
		case *ast.CaseClause:
			list = b.Body
		case *ast.CommClause:
			list = b.Body
		}
		for i, s := range list {
			if ifs, ok := s.(*ast.IfStmt); ok {
				out[ifs] = list[:i]
			}
		}
		return true
	})
	return out
}

// toldBefore is whether one of stmts is an if that leaves with every error but the kind it names
// (if err != nil && !errors.Is(err, X) { return err }): the error that is left is X.
func (f *folder) toldBefore(stmts []ast.Stmt) bool {
	return slices.ContainsFunc(stmts, func(s ast.Stmt) bool {
		ifs, ok := s.(*ast.IfStmt)
		return ok && f.examining(ifs.Cond) && f.tells(ifs.Cond, false) && leaves(ifs.Body)
	})
}

// tells is whether cond being value means that the error is nil or of a kind cond names.
func (f *folder) tells(cond ast.Expr, value bool) bool {
	switch c := ast.Unparen(cond).(type) {
	case *ast.UnaryExpr:
		return c.Op == token.NOT && f.tells(c.X, !value)
	case *ast.BinaryExpr:
		switch {
		case c.Op == token.LAND && value, c.Op == token.LOR && !value:
			return f.tells(c.X, value) || f.tells(c.Y, value)
		case c.Op == token.LAND, c.Op == token.LOR:
			return f.tells(c.X, value) && f.tells(c.Y, value)
		case isNilIdent(c.X) || isNilIdent(c.Y):
			if f.isErr(c.X) || f.isErr(c.Y) {
				return value == (c.Op == token.EQL)
			}
			return f.examining(c) && value == (c.Op == token.NEQ)
		case c.Op == token.NEQ:
			return !value && f.examining(c)
		}
	}
	return value && f.examining(cond)
}

// nilTestBranch is the error variable of a test that is exactly err != nil or err == nil, and the
// branch of ifs that runs when it failed.
func nilTestBranch(pass *analysis.Pass, ifs *ast.IfStmt, test ast.Expr) (types.Object, *ast.BlockStmt) {
	bin, ok := ast.Unparen(test).(*ast.BinaryExpr)
	if !ok || (bin.Op != token.NEQ && bin.Op != token.EQL) {
		return nil, nil
	}
	x, xok := ast.Unparen(bin.X).(*ast.Ident)
	y, yok := ast.Unparen(bin.Y).(*ast.Ident)
	if !xok || !yok || y.Name != "nil" {
		return nil, nil
	}
	obj := pass.TypesInfo.Uses[x]
	if obj == nil || obj.Type() == nil || obj.Type().String() != "error" {
		return nil, nil
	}
	if bin.Op == token.NEQ {
		return obj, ifs.Body
	}
	if els, isBlock := ifs.Else.(*ast.BlockStmt); isBlock {
		return obj, els
	}
	return nil, nil
}

// errAssigns lists, for each variable, the single calls assigned to it in f, in source order.
func errAssigns(pass *analysis.Pass, f *ast.File) map[types.Object][]errAssign {
	out := map[types.Object][]errAssign{}
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 {
			return true
		}
		call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, lhs := range as.Lhs {
			if id, isIdent := lhs.(*ast.Ident); isIdent {
				if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
					out[obj] = append(out[obj], errAssign{as.Pos(), call})
				}
			}
		}
		return true
	})
	return out
}

// fromBareLookPath is whether the latest assignment before pos is a call of os/exec.LookPath with a
// constant name that holds no path separator: its only errors are exec.ErrNotFound and ErrDot, and
// both mean the program cannot be run from PATH. A name that may hold a separator returns a stat
// failure too, and a LookPath reached through a field or a variable may be any function.
func fromBareLookPath(pass *analysis.Pass, list []errAssign, pos token.Pos) bool {
	var last *errAssign
	for i := range list {
		if list[i].pos < pos {
			last = &list[i]
		}
	}
	if last == nil || len(last.call.Args) != 1 || !isPkgFunc(calledFunc(pass, last.call), "os/exec", "LookPath") {
		return false
	}
	tv, has := pass.TypesInfo.Types[last.call.Args[0]]
	return has && tv.Value != nil && tv.Value.Kind() == constant.String && !strings.Contains(constant.StringVal(tv.Value), "/")
}

// claimsAbsence is whether body holds a string constant with an absence word, or an error value
// named for absence.
func claimsAbsence(pass *analysis.Pass, body ast.Node) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		expr, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if tv, has := pass.TypesInfo.Types[expr]; has && tv.Value != nil && tv.Value.Kind() == constant.String {
			if absenceWords.MatchString(constant.StringVal(tv.Value)) {
				found = true
			}
			return false
		}
		var id *ast.Ident
		switch e := expr.(type) {
		case *ast.Ident:
			id = e
		case *ast.SelectorExpr:
			id = e.Sel
		}
		if id != nil && isAbsenceValue(pass, id) {
			found = true
		}
		return !found
	})
	return found
}

// isAbsenceValue is whether id is an error variable whose name stands for absence.
func isAbsenceValue(pass *analysis.Pass, id *ast.Ident) bool {
	v, ok := pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || v.Type().String() != "error" {
		return false
	}
	return absenceNames.MatchString(v.Name())
}

// examinesErr is whether body tells errVar's kinds apart: it is given to errors.Is, errors.As or
// errors.AsType, to os.IsNotExist and its kin, to a function named Absent or starting with Is, it
// is type-asserted or type-switched, or it is compared with a value.
func examinesErr(pass *analysis.Pass, body *ast.BlockStmt, errVar types.Object) bool {
	return containsExamine(body, errMatcher(pass, errVar))
}

// errMatcher is whether an expression is the variable errVar.
func errMatcher(pass *analysis.Pass, errVar types.Object) func(ast.Expr) bool {
	return func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && pass.TypesInfo.Uses[id] == errVar
	}
}

// containsExamine is whether n holds an examination of the error isErr names.
func containsExamine(n ast.Node, isErr func(ast.Expr) bool) bool {
	if n == nil {
		return false
	}
	found := false
	ast.Inspect(n, func(c ast.Node) bool {
		found = found || examines(c, isErr)
		return !found
	})
	return found
}

// folder judges one failure branch that examines its error: isErr names the error, and derived
// holds the variables assigned from an examination (gone := errors.Is(err, ErrGone)), which a
// test of stands for the examination.
type folder struct {
	pass    *analysis.Pass
	isErr   func(ast.Expr) bool
	derived map[types.Object]bool
}

// newFolder collects the variables of body assigned from an expression that examines the error.
func newFolder(pass *analysis.Pass, body *ast.BlockStmt, errVar types.Object) *folder {
	f := &folder{pass: pass, isErr: errMatcher(pass, errVar), derived: map[types.Object]bool{}}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, lhs := range as.Lhs {
			rhs := as.Rhs[min(i, len(as.Rhs)-1)]
			id, isIdent := lhs.(*ast.Ident)
			if isIdent && containsExamine(rhs, f.isErr) {
				f.derived[pass.TypesInfo.ObjectOf(id)] = true
			}
		}
		return true
	})
	return f
}

// examining is whether n tells the error's kinds apart, directly or through a derived variable.
func (f *folder) examining(n ast.Node) bool {
	if n == nil {
		return false
	}
	if containsExamine(n, f.isErr) {
		return true
	}
	found := false
	ast.Inspect(n, func(c ast.Node) bool {
		if id, ok := c.(*ast.Ident); ok && f.derived[f.pass.TypesInfo.Uses[id]] {
			found = true
		}
		return !found
	})
	return found
}

// foldsRemainder is whether, in a failure branch that examines its error, a claim of absence is
// made on a path the examination does not lead to: outside the body of an if or case that tested
// the error (an else, a default, a statement after the if), so the errors not told still read as
// absence. The rest of a block after an if that leaves with every other kind
// (if !errors.Is(err, X) { return }) is under the examination, as is the body of an if with a
// positive one.
func (f *folder) foldsRemainder(stmts []ast.Stmt) bool {
	for i, s := range stmts {
		if f.stmtFolds(s) {
			return true
		}
		if f.toldBefore(stmts[i : i+1]) {
			return false
		}
	}
	return false
}

// stmtFolds is whether s makes a claim of absence outside what an examination of the error guards.
func (f *folder) stmtFolds(s ast.Stmt) bool {
	switch st := s.(type) {
	case *ast.BlockStmt:
		return f.foldsRemainder(st.List)
	case *ast.IfStmt:
		return f.ifFolds(st)
	case *ast.SwitchStmt:
		tagged := st.Tag != nil && f.isErr(st.Tag)
		return f.clausesFold(st.Body, func(cc *ast.CaseClause) bool {
			return len(cc.List) > 0 && (tagged || slices.ContainsFunc(cc.List, func(e ast.Expr) bool { return f.examining(e) }))
		})
	case *ast.TypeSwitchStmt:
		typed := f.examining(st.Assign)
		return f.clausesFold(st.Body, func(cc *ast.CaseClause) bool { return typed && len(cc.List) > 0 })
	}
	if f.examining(s) {
		return false
	}
	return claimsAbsence(f.pass, s)
}

// ifFolds judges an if: a test of the error guards its body (positive) or its else (negated); the
// other arm, and every arm of an if that tests nothing, is judged for a claim.
func (f *folder) ifFolds(ifs *ast.IfStmt) bool {
	if !f.examining(ifs.Init) && !f.examining(ifs.Cond) {
		if claimsAbsence(f.pass, ifs.Cond) || (ifs.Init != nil && claimsAbsence(f.pass, ifs.Init)) {
			return true
		}
	}
	if !f.tells(ifs.Cond, true) && f.foldsRemainder(ifs.Body.List) {
		return true
	}
	return ifs.Else != nil && !f.tells(ifs.Cond, false) && f.stmtFolds(ifs.Else)
}

// clausesFold is whether a switch has a case clause that makes a claim without being guarded.
func (f *folder) clausesFold(body *ast.BlockStmt, guarded func(*ast.CaseClause) bool) bool {
	for _, c := range body.List {
		cc, isCase := c.(*ast.CaseClause)
		if isCase && !guarded(cc) && f.foldsRemainder(cc.Body) {
			return true
		}
	}
	return false
}

// examines is whether n tells an error's kinds apart, isErr naming the error.
func examines(n ast.Node, isErr func(ast.Expr) bool) bool {
	switch n := n.(type) {
	case *ast.CallExpr:
		name := namedCallee(n)
		if name != "Absent" && !strings.HasPrefix(name, "Is") && name != "As" && name != "AsType" {
			return false
		}
		return slices.ContainsFunc(n.Args, isErr)
	case *ast.TypeAssertExpr:
		return isErr(n.X)
	case *ast.BinaryExpr:
		return (n.Op == token.EQL || n.Op == token.NEQ) && (isErr(n.X) || isErr(n.Y)) && !isNilIdent(n.X) && !isNilIdent(n.Y)
	}
	return false
}

// namedCallee is the name of the function a call names, without its package or receiver.
func namedCallee(call *ast.CallExpr) string {
	fun := ast.Unparen(call.Fun)
	switch inst := fun.(type) {
	case *ast.IndexExpr:
		fun = inst.X
	case *ast.IndexListExpr:
		fun = inst.X
	}
	switch fn := fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.Ident:
		return fn.Name
	}
	return ""
}

// isNilIdent is whether e is the identifier nil.
func isNilIdent(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}
