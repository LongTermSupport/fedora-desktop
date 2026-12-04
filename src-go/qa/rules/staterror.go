package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// StatErrorDropped flags a stat whose error is only ever compared with nil.
var StatErrorDropped = &analysis.Analyzer{
	Name: "project_stat_error_dropped",
	Doc: `project_stat_error_dropped flags, outside test files, a stat of a path (os.Stat, os.Lstat,
fs.Stat, a Stat or Lstat of an os.Root or an fs.FS, a DirEntry's Info) whose error is used only by
being compared with nil, in either direction (err != nil, err == nil), and never otherwise read:
not wrapped, printed, returned, stored, given to errors.Is, os.IsNotExist or any call. The uses
are those in the if or switch the stat starts, or in the statements after it up to the next
assignment of the same variable.

A stat fails for two kinds of reason: the path is not there, or it could not be looked at (no
permission on a directory above it, a symbolic-link loop, an I/O error). Code that only compares
the error with nil says "not there" for both, so a decision taken on absence (start fresh, take
the other launcher, free a seat, report a file missing, skip a removal) is taken on a failure to
look (Plan 00266, transcript.For: an unreadable transcript was "not there", so RepairLauncher
could take the other launcher's). A helper that returns err == nil && info.IsDir() is the same
decision handed to every caller as a bool.

Not caught: a stat of an open file ((*os.File).Stat, fs.File's Stat: it names no path); a stat
through a function value or a field; the error assigned to a variable another function reads.

How to fix: say the error (wrap it, or print it with the refusal), or tell absence from a failure
with fsx.Absent(err) (or errors.Is(err, fs.ErrNotExist)) and treat the failure as one: a helper
that answers "is it there" returns the failure too.`,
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
				statDropped(pass, n.Init, []ast.Node{n})
			case *ast.SwitchStmt:
				statDropped(pass, n.Init, []ast.Node{n})
			case *ast.BlockStmt:
				statInList(pass, n.List)
			case *ast.CaseClause:
				statInList(pass, n.Body)
			case *ast.CommClause:
				statInList(pass, n.Body)
			}
			return true
		})
	}
}

// statInList judges each stat in list against the statements after it, up to the next one that
// assigns the same error variable.
func statInList(pass *analysis.Pass, list []ast.Stmt) {
	for i, stmt := range list {
		_, errVar := statAssign(pass, stmt)
		if errVar == nil {
			continue
		}
		window := []ast.Node{}
		for _, next := range list[i+1:] {
			if assignsErrVar(pass, next, errVar) {
				break
			}
			window = append(window, next)
		}
		statDropped(pass, stmt, window)
	}
}

// statDropped reports stmt when it assigns a stat's error and window uses it only in comparisons
// with nil.
func statDropped(pass *analysis.Pass, stmt ast.Stmt, window []ast.Node) {
	call, errVar := statAssign(pass, stmt)
	if errVar == nil || !onlyNilTests(pass, window, errVar) {
		return
	}
	pass.Reportf(call.Pos(), "%s's error is dropped: a path that could not be looked at is taken for one that is not there (project_stat_error_dropped); say the error, or tell fsx.Absent(err) from a failure", calledFunc(pass, call).FullName())
}

// statAssign is the stat call stmt assigns, and the variable its error goes to.
func statAssign(pass *analysis.Pass, stmt ast.Stmt) (*ast.CallExpr, types.Object) {
	as, ok := stmt.(*ast.AssignStmt)
	if !ok || len(as.Rhs) != 1 || len(as.Lhs) != 2 {
		return nil, nil
	}
	call, ok := as.Rhs[0].(*ast.CallExpr)
	if !ok || !isStatCall(calledFunc(pass, call)) {
		return nil, nil
	}
	id, ok := as.Lhs[1].(*ast.Ident)
	if !ok || id.Name == "_" {
		return nil, nil
	}
	return call, pass.TypesInfo.ObjectOf(id)
}

// isStatCall is whether f looks at a path: os.Stat and os.Lstat, fs.Stat, a Stat or Lstat method
// (os.Root, an fs.StatFS) that returns a file's info and an error, or a DirEntry's Info. The
// methods of an open file are not: they name no path.
func isStatCall(f *types.Func) bool {
	if f == nil {
		return false
	}
	if isPkgFunc(f, "os", "Stat") || isPkgFunc(f, "os", "Lstat") || isPkgFunc(f, "io/fs", "Stat") {
		return true
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Recv() == nil || !returnsInfoAndError(sig) {
		return false
	}
	switch f.Name() {
	case "Stat", "Lstat":
		return !isOpenFile(sig.Recv().Type())
	case "Info":
		return receiverIs(sig.Recv().Type(), "io/fs", "DirEntry")
	}
	return false
}

// returnsInfoAndError is whether sig returns (fs.FileInfo, error).
func returnsInfoAndError(sig *types.Signature) bool {
	res := sig.Results()
	if res.Len() != 2 || res.At(1).Type().String() != "error" {
		return false
	}
	return types.TypeString(types.Unalias(res.At(0).Type()), nil) == "io/fs.FileInfo"
}

// isOpenFile is whether t is an open file: *os.File or fs.File.
func isOpenFile(t types.Type) bool {
	return receiverIs(t, "os", "File") || receiverIs(t, "io/fs", "File")
}

// receiverIs is whether t, or what it points to, is the named type pkgPath.name.
func receiverIs(t types.Type, pkgPath, name string) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == pkgPath && named.Obj().Name() == name
}

// assignsErrVar is whether n assigns errVar anywhere inside it.
func assignsErrVar(pass *analysis.Pass, n ast.Node, errVar types.Object) bool {
	found := false
	ast.Inspect(n, func(m ast.Node) bool {
		as, ok := m.(*ast.AssignStmt)
		if !ok {
			return !found
		}
		for _, lhs := range as.Lhs {
			if id, isIdent := lhs.(*ast.Ident); isIdent && pass.TypesInfo.ObjectOf(id) == errVar {
				found = true
			}
		}
		return !found
	})
	return found
}

// onlyNilTests is whether errVar is used at least once in window, and every use is one side of an
// == or != against nil.
func onlyNilTests(pass *analysis.Pass, window []ast.Node, errVar types.Object) bool {
	uses := map[*ast.Ident]bool{}
	tests := map[*ast.Ident]bool{}
	for _, n := range window {
		ast.Inspect(n, func(m ast.Node) bool {
			switch m := m.(type) {
			case *ast.Ident:
				if pass.TypesInfo.Uses[m] == errVar {
					uses[m] = true
				}
			case *ast.BinaryExpr:
				if id := nilTested(pass, m, errVar); id != nil {
					tests[id] = true
				}
			}
			return true
		})
	}
	if len(uses) == 0 {
		return false
	}
	for id := range uses {
		if !tests[id] {
			return false
		}
	}
	return true
}

// nilTested is the identifier of errVar when bin is errVar == nil or errVar != nil, else nil.
func nilTested(pass *analysis.Pass, bin *ast.BinaryExpr, errVar types.Object) *ast.Ident {
	if bin.Op != token.EQL && bin.Op != token.NEQ {
		return nil
	}
	x, xIdent := ast.Unparen(bin.X).(*ast.Ident)
	y, yIdent := ast.Unparen(bin.Y).(*ast.Ident)
	switch {
	case xIdent && yIdent && y.Name == "nil" && pass.TypesInfo.Uses[x] == errVar:
		return x
	case xIdent && yIdent && x.Name == "nil" && pass.TypesInfo.Uses[y] == errVar:
		return y
	}
	return nil
}
