package rules

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// termPkg owns the tools' exit codes, term.ExitCode, and the translation of another program's
// code into one of them, term.FromChild.
const termPkg = "internal/term"

// codeField is the field an error type carries a program's exit code in.
const codeField = "Code"

// passThroughFn is term's named pass-through of a child's own code, and passThroughPkgs the
// commands whose spec makes the child's code their own, so may call it (owner's standing rule
// of 2 Dec, "We should always fix a stricter than purpose problem"; issue #471 question 2):
// git-prompt-git is git to the shell prompt (Plan 00266 review 4, P1 and P2), and vmtest's
// member-ssh and verify exit with the remote command's and the verifier's status (Plan 00192
// SPEC-vmtest.md E58, E60).
const passThroughFn = "PassThrough"

var passThroughPkgs = []string{"internal/promptgit", "internal/vmtest"}

// ChildExit forbids handing another program's exit code on as the tool's own.
var ChildExit = &analysis.Analyzer{
	Name: "project_child_exit",
	Doc: `project_child_exit flags a conversion to term.ExitCode (through an alias too) whose operand
reads the Code field of an error type (a struct whose value or pointer implements error:
execx.ExitError, agentbus.CommandError, declare.Error), directly, inside an expression, or
through a local variable assigned or declared (var c = ...) from such a read in the same
function. The internal/term
package itself, which owns the translation, is not judged, and nor are test files.

A tool documents its exit codes, and the person's shell names the ones it knows: ccy --teams
with a team this host does not have exited 78, the code agent-bus seat choose had exited with,
which no ccy usage text named, and the owner's prompt reported "Unknown error code". A child's
code means what the child's documentation says, which is not the tool's.

It also flags a call of term.PassThrough, which keeps a child's code whole, outside the commands
whose spec makes the child's code their own (internal/promptgit, internal/vmtest): there the
child's code is documented as the tool's, so the hazard cannot arise.

Not caught: a code returned by a helper function as an int (helperExitCode(err)), a Code field
read in another function and passed in as a plain int, and a field named other than Code.

How to fix: term.FromChild(code), which keeps a code the tools document and makes any other a
failure; say the child's own code in the message if it helps. A command that stands in for
another program, and whose spec says so, is added to passThroughPkgs by the owner's decision,
and calls term.PassThrough.`,
	Run:        perPass(runChildExit),
	ResultType: noResultType,
}

func runChildExit(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), termPkg) {
		return
	}
	passes := slices.ContainsFunc(passThroughPkgs, func(p string) bool { return ownedBy(pass.Pkg.Path(), p) })
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				checkChildExit(pass, fd.Body)
				if !passes {
					checkPassThrough(pass, fd.Body)
				}
			}
		}
	}
}

// checkPassThrough reports each call of term.PassThrough in body.
func checkPassThrough(pass *analysis.Pass, body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		if fn := calledFunc(pass, call); fn != nil && fn.Name() == passThroughFn && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), termPkg) {
			pass.Reportf(call.Pos(), "term.PassThrough outside a command whose spec makes the child's code its own: translate it with term.FromChild")
		}
		return true
	})
}

// checkChildExit judges one function body, its function literals with it: the locals that hold
// a child's code are found to a fixed point, then every conversion to term.ExitCode is judged.
func checkChildExit(pass *analysis.Pass, body *ast.BlockStmt) {
	tainted := map[types.Object]bool{}
	for changed := true; changed; {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			lhs, rhs := bindings(n)
			for i := range lhs {
				obj := identObject(pass, lhs[i])
				if obj != nil && !tainted[obj] && readsChildCode(pass, rhs[i], tainted) {
					tainted[obj] = true
					changed = true
				}
			}
			return true
		})
	}
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && len(call.Args) == 1 && isExitCodeConversion(pass, call) && readsChildCode(pass, call.Args[0], tainted) {
			pass.Reportf(call.Pos(), "another program's exit code becomes this tool's own: translate it with term.FromChild")
		}
		return true
	})
}

// bindings are the names and values n gives, pairwise: an assignment's sides, or a var
// declaration's names and values; nil when n binds none or not one value per name.
func bindings(n ast.Node) ([]ast.Expr, []ast.Expr) {
	var lhs, rhs []ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		lhs, rhs = n.Lhs, n.Rhs
	case *ast.ValueSpec:
		for _, name := range n.Names {
			lhs = append(lhs, name)
		}
		rhs = n.Values
	}
	if len(lhs) != len(rhs) {
		return nil, nil
	}
	return lhs, rhs
}

// identObject is the variable an assignment's left side names, or nil.
func identObject(pass *analysis.Pass, e ast.Expr) types.Object {
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	if obj := pass.TypesInfo.Defs[id]; obj != nil {
		return obj
	}
	return pass.TypesInfo.Uses[id]
}

// readsChildCode is whether e reads an error's Code field or a local holding one.
func readsChildCode(pass *analysis.Pass, e ast.Expr, tainted map[types.Object]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			found = found || isErrorCodeField(pass, n)
		case *ast.Ident:
			found = found || tainted[pass.TypesInfo.Uses[n]]
		case *ast.FuncLit:
			return false
		}
		return !found
	})
	return found
}

// isErrorCodeField is sel the Code field of a struct whose value or pointer is an error.
func isErrorCodeField(pass *analysis.Pass, sel *ast.SelectorExpr) bool {
	s, found := pass.TypesInfo.Selections[sel]
	if !found || s.Kind() != types.FieldVal || s.Obj().Name() != codeField {
		return false
	}
	recv := s.Recv()
	if ptr, isPtr := recv.(*types.Pointer); isPtr {
		recv = ptr.Elem()
	}
	errType, ok := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	if !ok {
		return false
	}
	return types.Implements(recv, errType) || types.Implements(types.NewPointer(recv), errType)
}

// isFromChild is whether fn is term.FromChild, the translation of a child's code.
func isFromChild(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() == nil && fn.Name() == "FromChild" && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), termPkg)
}

// isExitCodeConversion is whether call converts to term.ExitCode.
func isExitCodeConversion(pass *analysis.Pass, call *ast.CallExpr) bool {
	tv, found := pass.TypesInfo.Types[call.Fun]
	if !found || !tv.IsType() {
		return false
	}
	named, ok := types.Unalias(tv.Type).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "ExitCode" && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), termPkg)
}
