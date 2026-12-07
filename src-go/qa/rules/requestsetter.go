package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// RequestSetterLogged forbids handing the engine a state change under a request's deadline and
// only logging its failure.
var RequestSetterLogged = &analysis.Analyzer{
	Name: "project_request_setter_logged",
	Doc: `project_request_setter_logged flags, outside teamchat's engine package
(internal/teamchat/member/engine) and outside test files, a call of an engine.Engine method
named Set... that takes a context.Context first and returns an error, when the context given is
a request's and the error reaches no return of the function (or function literal) the call is
in: discarded, passed to a log line (logErr, logf, log.Print) or held in a variable no return
names.

A request's context is followed within the package: the context.Context parameters of a
function that also takes a wire.Request (the hook handler, the engine's Serve), the
context.Context parameters of every function of the package that is handed one, and a context
derived from one (context.WithTimeout and the like assigned to a context variable).

A request's context ends at the request's deadline (300 ms for a hook). An engine setter is a
turn on the engine's state goroutine, which takes one op at a time; when it is busy past the
deadline the setter fails with nothing changed. Logged and dropped, the change is never made:
issue 73's SessionStart told the engine the session's socket and transcript once, under the
hook's deadline, logged "context canceled", and delivery stayed dead for good while status
showed the seat healthy, as nothing ever told it again.

Not flagged: a setter on a context that is not a request's (the link's run context ends only
with the link, so its failure is the link ending); a setter whose failure is returned, so the
request fails and its client sees it; a read (HookView); the engine itself; a test file.
Cross-package flow is not followed: a request's context handed to another package's function
that calls a setter is not seen.

How to fix: hand the change to a goroutine on the link's run context that applies it until it
is accepted (a latest-wins slot, as the link's session facts are), and let the request answer
without waiting for it; or return the failure to the request.`,
	Run:        perPass(runRequestSetterLogged),
	ResultType: noResultType,
}

const requestSetterMsg = "an engine setter given a request's context whose failure is only logged (project_request_setter_logged): " +
	"the change is lost when the state goroutine is busy past the deadline; apply it on the run context until it is accepted"

func runRequestSetterLogged(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), teamchatEnginePkg) {
		return
	}
	scoped := requestContexts(pass)
	if len(scoped) == 0 {
		return
	}
	isScoped := func(e ast.Expr) bool {
		id, isID := ast.Unparen(e).(*ast.Ident)
		return isID && scoped[pass.TypesInfo.Uses[id]]
	}
	match := func(call *ast.CallExpr) bool {
		return isEngineSetter(pass, call) && len(call.Args) > 0 && isScoped(call.Args[0])
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var body *ast.BlockStmt
			switch fn := n.(type) {
			case *ast.FuncDecl:
				body = fn.Body
			case *ast.FuncLit:
				body = fn.Body
			}
			if body != nil {
				for _, call := range unreturned(pass, body, match) {
					pass.Reportf(call.Pos(), "%s", requestSetterMsg)
				}
			}
			return true
		})
	}
}

// requestContexts is every context variable of the package's non-test files that holds a
// request's context: the context parameters of a function that takes a wire.Request, then, to a
// fixed point, the context parameters of a package function called with one and the context
// variables assigned from a call given one.
func requestContexts(pass *analysis.Pass) map[types.Object]bool {
	scoped := map[types.Object]bool{}
	var files []*ast.File
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			files = append(files, f)
		}
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if sig, ok := funcSignature(pass, n); ok && takesRequest(sig) {
				markContextParams(sig, func(int) bool { return true }, scoped)
			}
			return true
		})
	}
	for {
		before := len(scoped)
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				spread(pass, n, scoped)
				return true
			})
		}
		if len(scoped) == before {
			return scoped
		}
	}
}

// funcSignature is the signature of a function declaration or literal.
func funcSignature(pass *analysis.Pass, n ast.Node) (*types.Signature, bool) {
	var t types.Type
	switch fn := n.(type) {
	case *ast.FuncDecl:
		obj := pass.TypesInfo.Defs[fn.Name]
		if obj == nil {
			return nil, false
		}
		t = obj.Type()
	case *ast.FuncLit:
		t = pass.TypesInfo.TypeOf(fn)
	default:
		return nil, false
	}
	sig, ok := t.(*types.Signature)
	return sig, ok
}

// spread carries a request's context one step through n: into a callee's parameter, or into a
// variable assigned from a call given one.
func spread(pass *analysis.Pass, n ast.Node, scoped map[types.Object]bool) {
	switch x := n.(type) {
	case *ast.CallExpr:
		spreadToCallee(pass, x, scoped)
	case *ast.AssignStmt:
		spreadToAssigned(pass, x.Lhs, x.Rhs, scoped)
	case *ast.ValueSpec:
		lhs := make([]ast.Expr, len(x.Names))
		for i, name := range x.Names {
			lhs[i] = name
		}
		spreadToAssigned(pass, lhs, x.Values, scoped)
	}
}

// spreadToCallee marks the context parameters of a function of this package that call hands a
// request's context.
func spreadToCallee(pass *analysis.Pass, call *ast.CallExpr, scoped map[types.Object]bool) {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() != pass.Pkg {
		return
	}
	sig, isSig := fn.Origin().Type().(*types.Signature)
	if !isSig {
		return
	}
	markContextParams(sig, func(i int) bool { return i < len(call.Args) && namesScoped(pass, call.Args[i], scoped) }, scoped)
}

// spreadToAssigned marks each context variable on the left of an assignment whose right side
// holds a call given a request's context (context.WithTimeout(ctx, …) and the like).
func spreadToAssigned(pass *analysis.Pass, lhs, rhs []ast.Expr, scoped map[types.Object]bool) {
	derived := false
	for _, r := range rhs {
		call, isCall := ast.Unparen(r).(*ast.CallExpr)
		if !isCall {
			continue
		}
		for _, a := range call.Args {
			derived = derived || namesScoped(pass, a, scoped)
		}
	}
	if !derived {
		return
	}
	for _, l := range lhs {
		id, isID := l.(*ast.Ident)
		if !isID || id.Name == "_" {
			continue
		}
		if obj := identObj(pass, id); obj != nil && isContextType(obj.Type()) {
			scoped[obj] = true
		}
	}
}

func namesScoped(pass *analysis.Pass, e ast.Expr, scoped map[types.Object]bool) bool {
	id, isID := ast.Unparen(e).(*ast.Ident)
	return isID && scoped[pass.TypesInfo.Uses[id]]
}

// markContextParams marks each context parameter of sig whose index pick accepts.
func markContextParams(sig *types.Signature, pick func(int) bool, scoped map[types.Object]bool) {
	for i := range sig.Params().Len() {
		p := sig.Params().At(i)
		if isContextType(p.Type()) && pick(i) {
			scoped[p] = true
		}
	}
}

// takesRequest is whether sig has a wire.Request parameter (or a pointer to one).
func takesRequest(sig *types.Signature) bool {
	for i := range sig.Params().Len() {
		t := sig.Params().At(i).Type()
		if p, isPtr := t.(*types.Pointer); isPtr {
			t = p.Elem()
		}
		if named, isNamed := t.(*types.Named); isNamed {
			obj := named.Obj()
			if obj.Name() == "Request" && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), teamchatWirePkg) {
				return true
			}
		}
	}
	return false
}

func isContextType(t types.Type) bool {
	named, isNamed := t.(*types.Named)
	if !isNamed {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "Context" && obj.Pkg() != nil && obj.Pkg().Path() == "context"
}

// isEngineSetter is whether call is an engine.Engine method named Set... taking a context first
// and returning an error last.
func isEngineSetter(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn := calledFunc(pass, call)
	if fn == nil || !strings.HasPrefix(fn.Name(), "Set") {
		return false
	}
	sig, isSig := fn.Type().(*types.Signature)
	if !isSig || sig.Recv() == nil || sig.Params().Len() == 0 || sig.Results().Len() == 0 {
		return false
	}
	if !isContextType(sig.Params().At(0).Type()) {
		return false
	}
	if !types.Identical(sig.Results().At(sig.Results().Len()-1).Type(), types.Universe.Lookup("error").Type()) {
		return false
	}
	recv := sig.Recv().Type()
	if p, isPtr := recv.(*types.Pointer); isPtr {
		recv = p.Elem()
	}
	named, isNamed := recv.(*types.Named)
	if !isNamed {
		return false
	}
	obj := named.Obj()
	return obj.Name() == "Engine" && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), teamchatEnginePkg)
}
