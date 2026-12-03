package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// StatErrorDropped flags a stat whose error is tested and then never read.
var StatErrorDropped = &analysis.Analyzer{
	Name: "project_stat_error_dropped",
	Doc: `project_stat_error_dropped flags, outside test files, a call of os.Stat or os.Lstat whose
error is tested with err != nil (alone or in an || with other terms) and then never read in the
if's body or its else: in the if's own init, or as the statement just before the if.

A stat fails for two kinds of reason: the path is not there, or it could not be looked at (no
permission on a directory above it, a symbolic-link loop, an I/O error). Code that drops the error
says "not there" for both, so a decision taken on absence (start fresh, take the other launcher,
free a seat) is taken on a failure to look (Plan 00266, transcript.For: an unreadable transcript
was "not there", so RepairLauncher could take the other launcher's).

Not caught: err == nil tested and its else taken as absence; the error assigned to a variable
read only after the if; a stat through another API (fs.Stat, (*os.File).Stat, os.Root).

How to fix: say the error (wrap it, or print it with the refusal), or tell absence from a failure
with errors.Is(err, fs.ErrNotExist) and treat the failure as one.`,
	Run:        perPass(runStatErrorDropped),
	ResultType: noResultType,
}

func runStatErrorDropped(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.IfStmt:
				statDropped(pass, n.Init, n)
			case *ast.BlockStmt:
				statBeforeIf(pass, n.List)
			case *ast.CaseClause:
				statBeforeIf(pass, n.Body)
			case *ast.CommClause:
				statBeforeIf(pass, n.Body)
			}
			return true
		})
	}
}

// statBeforeIf judges each stat that is the statement just before an if with no init.
func statBeforeIf(pass *analysis.Pass, list []ast.Stmt) {
	for i := 0; i+1 < len(list); i++ {
		if ifs, ok := list[i+1].(*ast.IfStmt); ok && ifs.Init == nil {
			statDropped(pass, list[i], ifs)
		}
	}
}

// statDropped reports stmt when it assigns a stat's error that ifs tests with != nil and never reads.
func statDropped(pass *analysis.Pass, stmt ast.Stmt, ifs *ast.IfStmt) {
	call, errVar := statAssign(pass, stmt)
	if errVar == nil || !testsNotNil(pass, ifs.Cond, errVar) {
		return
	}
	if reads(pass, ifs.Body, errVar) || (ifs.Else != nil && reads(pass, ifs.Else, errVar)) {
		return
	}
	pass.Reportf(call.Pos(), "os.%s's error is dropped: a path that could not be looked at is taken for one that is not there (project_stat_error_dropped); say the error, or tell errors.Is(err, fs.ErrNotExist) from a failure", calledFunc(pass, call).Name())
}

// statAssign is the os.Stat or os.Lstat call stmt assigns, and the variable its error goes to.
func statAssign(pass *analysis.Pass, stmt ast.Stmt) (*ast.CallExpr, types.Object) {
	as, ok := stmt.(*ast.AssignStmt)
	if !ok || len(as.Rhs) != 1 || len(as.Lhs) != 2 {
		return nil, nil
	}
	call, ok := as.Rhs[0].(*ast.CallExpr)
	if !ok {
		return nil, nil
	}
	fn := calledFunc(pass, call)
	if !isPkgFunc(fn, "os", "Stat") && !isPkgFunc(fn, "os", "Lstat") {
		return nil, nil
	}
	id, ok := as.Lhs[1].(*ast.Ident)
	if !ok || id.Name == "_" {
		return nil, nil
	}
	return call, pass.TypesInfo.ObjectOf(id)
}

// testsNotNil is whether cond is errVar != nil, or an || with that among its terms.
func testsNotNil(pass *analysis.Pass, cond ast.Expr, errVar types.Object) bool {
	cond = ast.Unparen(cond)
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if bin.Op == token.LOR {
		return testsNotNil(pass, bin.X, errVar) || testsNotNil(pass, bin.Y, errVar)
	}
	x, isIdent := ast.Unparen(bin.X).(*ast.Ident)
	y, isNil := ast.Unparen(bin.Y).(*ast.Ident)
	return bin.Op == token.NEQ && isIdent && isNil && y.Name == "nil" && pass.TypesInfo.Uses[x] == errVar
}

// reads is whether n uses errVar anywhere.
func reads(pass *analysis.Pass, n ast.Node, errVar types.Object) bool {
	found := false
	ast.Inspect(n, func(m ast.Node) bool {
		if id, ok := m.(*ast.Ident); ok && pass.TypesInfo.Uses[id] == errVar {
			found = true
		}
		return !found
	})
	return found
}
