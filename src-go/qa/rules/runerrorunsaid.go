package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/cfg"
	"golang.org/x/tools/go/types/typeutil"
)

// RunErrorUnsaid flags a command's run whose error leaves the function by no path's end.
var RunErrorUnsaid = &analysis.Analyzer{
	Name: "project_run_error_unsaid",
	Doc: `project_run_error_unsaid flags, outside test files, a call of the kit's execx runner (Run, or
execx.Combined) from which some path reaches the function's end with the run's error unsaid: not
returned, not of a kind the path tested for, and not said.

The caller takes what the function answers for the command's own answer, when the command gave
none. The error counts whichever of Stdout, Stderr and the exit code is read, and also when none is:
a check that did not run is no pass.

RIGHT, on every path:
 - return the error, bare or wrapped;
 - test its kind (errors.Is, errors.As, execx.ExitedNonZero, or a function of the package that does)
   and return or say every other kind: naming one kind and letting the rest fall through is a finding;
 - say it in a normal run, through one of the writers in runErrorSayers. A log line shown only with a
   debug flag is not on that list. A new writer goes on the list with a test that was red without it;
 - after testing the error itself, state a failure and end in one: an error, a non-zero exit, false.
A first source that is absent may be left quietly for a second one; one that failed in another way
is said first.

A copy, a text or a list of errors holds the error only on a path that put it there. The rule stops
where the error is stored outside a local variable, sent on a channel, or kept as what a function of
the package made of it: that code answers for it from there. A caller of a function that hands the
runner's error on is not judged. Its neighbours:
project_error_folded_to_absence judges an error turned into "not there", and
project_runner_verdict_dropped the qa runner's verdict fields.`,
	Run:        perPass(runRunErrorUnsaid),
	ResultType: noResultType,
}

const runErrorMessage = "a command's run whose error is neither returned, handled by its kind, nor said where the path ends at line %d: the answer there is taken for the command's own (project_run_error_unsaid)"

// runErrorFailers are the writers that state a failure whatever they are given.
var runErrorFailers = []string{"fail", "failf", "failErr", "badf", "errLine", "warn", "warnf", "problem", "logError", "failed", "probeFailed", "previewFailed"}

// runErrorSayers are the calls that say, in a normal run, the error they are given.
var runErrorSayers = append([]string{"say", "f", "Print", "Fprint", "Fprintf", "Fprintln", "Line", "panic"}, runErrorFailers...)

// objects is a set of variables.
type objects map[types.Object]bool

// runCall is one judged run: its error, and the variables that say something of it.
type runCall struct {
	pass *analysis.Pass
	err  types.Object
	// made are the errors and lists of errors made from it, texts the strings and lists of them,
	// oks the results of a kind test.
	made, texts, oks objects
	// ends are the errors that say why a context ended.
	ends objects
	// results are the function's named results.
	results objects
	// decls are the functions of the package judged.
	decls map[*types.Func]*ast.FuncDecl
}

// runPath is what is known at one point of one path from the run.
type runPath struct {
	// set is whether a test of the error itself said it is not nil.
	set bool
	// stated is whether a failure was stated since, without the error's text.
	stated bool
	// kept is whether the error was put in one of made or texts, which hold it only from there.
	kept bool
}

// runVisit is a block reached in one state.
type runVisit struct {
	block *cfg.Block
	path  runPath
}

// unsaidWalk follows every path from one run on which its error is still unsaid.
type unsaidWalk struct {
	rc       *runCall
	at       *ast.AssignStmt
	seen     map[runVisit]bool
	reported bool
}

func runRunErrorUnsaid(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch fn := n.(type) {
			case *ast.FuncDecl:
				if fn.Body != nil {
					judgeRunErrors(pass, fn.Type, fn.Body)
				}
			case *ast.FuncLit:
				judgeRunErrors(pass, fn.Type, fn.Body)
			}
			return true
		})
	}
}

func judgeRunErrors(pass *analysis.Pass, sig *ast.FuncType, body *ast.BlockStmt) {
	graph := cfg.New(body, func(call *ast.CallExpr) bool { return namedCallee(call) != "panic" })
	for _, b := range graph.Blocks {
		if !b.Live {
			continue
		}
		for i, n := range b.Nodes {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				continue
			}
			if rc := newRunCall(pass, sig, body, as); rc != nil {
				w := &unsaidWalk{rc: rc, at: as, seen: map[runVisit]bool{}}
				w.block(b, i+1, runPath{})
			}
		}
	}
}

// newRunCall is the run as assigns, or nil when as is not one.
func newRunCall(pass *analysis.Pass, sig *ast.FuncType, body *ast.BlockStmt, as *ast.AssignStmt) *runCall {
	if len(as.Rhs) != 1 || len(as.Lhs) != 2 {
		return nil
	}
	call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok || !isExecxRun(calledFunc(pass, call)) {
		return nil
	}
	errID, ok := as.Lhs[1].(*ast.Ident)
	if !ok || errID.Name == "_" {
		return nil
	}
	rc := &runCall{
		pass: pass, err: pass.TypesInfo.ObjectOf(errID),
		made: objects{}, texts: objects{}, oks: objects{}, ends: objects{}, results: objects{},
		decls: declsByFunc(pass),
	}
	if rc.err == nil {
		return nil
	}
	if sig.Results != nil {
		for _, field := range sig.Results.List {
			for _, name := range field.Names {
				rc.results[pass.TypesInfo.ObjectOf(name)] = true
			}
		}
	}
	rc.follow(body)
	return rc
}

// isExecxRun is whether fn runs a command through the kit's execx and gives its error back.
func isExecxRun(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && strings.HasSuffix(fn.Pkg().Path(), "/execx") &&
		(fn.Name() == "Run" || fn.Name() == "Combined")
}

// follow finds the variables made from the error: an error, a text, a kind test's ok.
func (rc *runCall) follow(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		switch {
		case len(as.Rhs) == 1 && len(as.Lhs) == 2 && rc.kindTest(as.Rhs[0], true):
			rc.note(rc.oks, as.Lhs[1])
			rc.note(rc.made, as.Lhs[0])
		case len(as.Lhs) != len(as.Rhs):
		case len(as.Rhs) == 1 && rc.contextError(as.Rhs[0]):
			rc.note(rc.ends, as.Lhs[0])
		default:
			for i, lhs := range as.Lhs {
				rc.madeFrom(lhs, as.Rhs[i])
			}
		}
		return true
	})
}

// madeFrom notes lhs when rhs makes an error or a text from the error.
func (rc *runCall) madeFrom(lhs, rhs ast.Expr) {
	t := rc.pass.TypesInfo.TypeOf(lhs)
	if t == nil || !rc.names(rhs, true) {
		return
	}
	if list, ok := t.Underlying().(*types.Slice); ok {
		t = list.Elem()
	}
	if isError(t) {
		rc.note(rc.made, lhs)
	} else if basic, ok := t.Underlying().(*types.Basic); ok && basic.Info()&types.IsString != 0 {
		rc.note(rc.texts, lhs)
	}
}

func (rc *runCall) note(in objects, lhs ast.Expr) {
	id, ok := lhs.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	if obj := rc.pass.TypesInfo.ObjectOf(id); obj != nil && obj != rc.err {
		in[obj] = true
	}
}

// kindTest is whether e is a call that tests the error's kind.
func (rc *runCall) kindTest(e ast.Expr, kept bool) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || !slices.ContainsFunc(call.Args, func(a ast.Expr) bool { return rc.names(a, kept) }) {
		return false
	}
	name := namedCallee(call)
	return name == "As" || name == "AsType" || name == "ExitedNonZero" || name == "Absent" || strings.HasPrefix(name, "Is")
}

// ownTest is whether call gives the error to a function of the package judged that itself tests
// its kind, with errors.Is, errors.As or errors.AsType on that parameter.
func (rc *runCall) ownTest(call *ast.CallExpr, kept bool) bool {
	return rc.inOwn(call, func(a ast.Node) bool { return rc.names(a, kept) }, func(m ast.Node, param types.Object) bool {
		test, ok := m.(*ast.CallExpr)
		if !ok || len(test.Args) == 0 {
			return false
		}
		// typeutil.Callee, not calledFunc: that one does not see a call with its type argument written.
		fn, isFn := typeutil.Callee(rc.pass.TypesInfo, test).(*types.Func)
		id, isID := ast.Unparen(test.Args[0]).(*ast.Ident)
		return isFn && isID && rc.pass.TypesInfo.Uses[id] == param &&
			(isPkgFunc(fn, "errors", "Is") || isPkgFunc(fn, "errors", "As") || isPkgFunc(fn, "errors", "AsType"))
	})
}

// inOwn is whether call gives an argument that picks accepts to a function of the package judged,
// in whose body does holds of some node and that argument's parameter.
func (rc *runCall) inOwn(call *ast.CallExpr, picks func(ast.Node) bool, does func(ast.Node, types.Object) bool) bool {
	fn := calledFunc(rc.pass, call)
	decl := rc.decls[fn]
	if fn == nil || decl == nil || decl.Body == nil {
		return false
	}
	params := fn.Signature().Params()
	for i, a := range call.Args {
		if i >= params.Len() || !picks(a) {
			continue
		}
		found := false
		ast.Inspect(decl.Body, func(m ast.Node) bool {
			found = found || m != nil && does(m, params.At(i))
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

// asksContext is whether m is a call that asks why a context ended: c, or any when c is nil.
func (rc *runCall) asksContext(m ast.Node, c types.Object) bool {
	call, ok := m.(*ast.CallExpr)
	if !ok {
		return false
	}
	var of ast.Expr
	if sel, isSel := ast.Unparen(call.Fun).(*ast.SelectorExpr); isSel && sel.Sel.Name == "Err" && len(call.Args) == 0 {
		of = sel.X
	} else if isPkgFunc(calledFunc(rc.pass, call), "context", "Cause") && len(call.Args) == 1 {
		of = call.Args[0]
	}
	if of == nil || !isContext(rc.pass.TypesInfo.TypeOf(of)) {
		return false
	}
	id, isID := ast.Unparen(of).(*ast.Ident)
	return c == nil || isID && rc.pass.TypesInfo.Uses[id] == c
}

// contextError is whether e asks why a context ended: by itself, or through a function of the
// package judged that takes a context alone, asks it, and answers with an error.
func (rc *runCall) contextError(e ast.Expr) bool {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		return rc.ends[rc.pass.TypesInfo.Uses[id]]
	}
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	if rc.asksContext(call, nil) {
		return true
	}
	return isError(rc.pass.TypesInfo.TypeOf(call)) && len(call.Args) == 1 &&
		rc.inOwn(call, func(ast.Node) bool { return true }, rc.asksContext)
}

// isRunError is whether o is the error or, once the error was kept, an error made from it.
func (rc *runCall) isRunError(o types.Object, kept bool) bool {
	return o == rc.err || kept && rc.made[o]
}

// names is whether n holds the error or, once it was kept, an error made from it.
func (rc *runCall) names(n ast.Node, kept bool) bool {
	return rc.holds(n, func(o types.Object) bool { return rc.isRunError(o, kept) })
}

func (rc *runCall) holds(n ast.Node, is func(types.Object) bool) bool {
	found := false
	ast.Inspect(n, func(m ast.Node) bool {
		if _, lit := m.(*ast.FuncLit); lit {
			return false
		}
		if id, ok := m.(*ast.Ident); ok {
			if obj := rc.pass.TypesInfo.Uses[id]; obj != nil && is(obj) {
				found = true
			}
		}
		return !found
	})
	return found
}

// runVerdict is what a condition's value says of the error.
type runVerdict struct {
	// handled: it is nil, or of the kind the test names.
	handled bool
	// set: it is not nil.
	set bool
	// ended: the run's context had ended, which is a failure stated.
	ended bool
}

func bothSay(x, y runVerdict) runVerdict {
	return runVerdict{x.handled && y.handled, x.set && y.set, x.ended && y.ended}
}

func eitherSays(x, y runVerdict) runVerdict {
	return runVerdict{x.handled || y.handled, x.set || y.set, x.ended || y.ended}
}

// says is what cond says of the error when it has the value.
func (rc *runCall) says(cond ast.Expr, value, kept bool) runVerdict {
	switch e := ast.Unparen(cond).(type) {
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			return rc.says(e.X, !value, kept)
		}
	case *ast.BinaryExpr:
		return rc.binarySays(e, value, kept)
	case *ast.CallExpr:
		return rc.callSays(e, value, kept)
	case *ast.Ident:
		if value && rc.oks[rc.pass.TypesInfo.Uses[e]] {
			return runVerdict{handled: true, set: true}
		}
	}
	return runVerdict{}
}

func (rc *runCall) binarySays(e *ast.BinaryExpr, value, kept bool) runVerdict {
	if e.Op == token.LAND || e.Op == token.LOR {
		x, y := rc.says(e.X, value, kept), rc.says(e.Y, value, kept)
		if (e.Op == token.LAND) == value {
			return eitherSays(x, y)
		}
		return bothSay(x, y)
	}
	if e.Op != token.EQL && e.Op != token.NEQ || !isNilIdent(e.Y) {
		return runVerdict{}
	}
	isNil := value == (e.Op == token.EQL)
	if rc.names(e.X, kept) {
		return runVerdict{handled: isNil, set: !isNil}
	}
	if !isNil && rc.contextError(e.X) {
		return runVerdict{set: true, ended: true}
	}
	return runVerdict{}
}

func (rc *runCall) callSays(e *ast.CallExpr, value, kept bool) runVerdict {
	if !value {
		return runVerdict{}
	}
	if rc.kindTest(e, kept) || rc.ownTest(e, kept) {
		return runVerdict{handled: true, set: true}
	}
	if namedCallee(e) == "Is" && len(e.Args) == 2 && rc.contextError(e.Args[0]) {
		return runVerdict{set: true, ended: true}
	}
	return runVerdict{}
}

func (w *unsaidWalk) report(end token.Pos) {
	if !w.reported {
		w.reported = true
		w.rc.pass.Reportf(w.at.Pos(), runErrorMessage, w.rc.pass.Fset.Position(end).Line)
	}
}

func (w *unsaidWalk) block(b *cfg.Block, from int, p runPath) {
	if from == 0 {
		if w.seen[runVisit{b, p}] {
			return
		}
		w.seen[runVisit{b, p}] = true
	}
	for i := from; i < len(b.Nodes); i++ {
		if cond, ok := b.Nodes[i].(ast.Expr); ok && i == len(b.Nodes)-1 && len(b.Succs) == 2 {
			w.branch(b, cond, p)
			return
		}
		var done bool
		if p, done = w.node(b.Nodes[i], p); done {
			return
		}
	}
	if len(b.Succs) == 0 && !p.stated {
		w.report(w.at.End())
	}
	for _, s := range b.Succs {
		w.block(s, 0, p)
	}
}

// branch follows the two edges of cond, the true one first, where the error is not handled.
func (w *unsaidWalk) branch(b *cfg.Block, cond ast.Expr, p runPath) {
	for j, s := range b.Succs {
		v := w.rc.says(cond, j == 0, p.kept)
		if v.handled || p.kept && w.rc.emptyList(cond, j == 0) {
			continue
		}
		w.block(s, 0, runPath{set: p.set || v.set, stated: p.stated || v.ended, kept: p.kept})
	}
}

// emptyList is whether cond, having the value, says that a list the error is kept in is empty: no
// path that put the error there goes that way.
func (rc *runCall) emptyList(cond ast.Expr, value bool) bool {
	e, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || value != (e.Op == token.EQL) || e.Op != token.EQL && e.Op != token.NEQ && e.Op != token.GTR {
		return false
	}
	zero, isLit := ast.Unparen(e.Y).(*ast.BasicLit)
	call, isCall := ast.Unparen(e.X).(*ast.CallExpr)
	return isLit && zero.Value == "0" && isCall && namedCallee(call) == "len" &&
		rc.holds(call, func(o types.Object) bool { return rc.made[o] || rc.texts[o] })
}

// node is the path after n, and whether it needs no more following.
func (w *unsaidWalk) node(n ast.Node, p runPath) (runPath, bool) {
	if ret, ok := n.(*ast.ReturnStmt); ok {
		if !w.returned(ret, p) && !w.failure(ret, p) {
			w.report(ret.Pos())
		}
		return p, true
	}
	if w.stored(n, p) || w.handedOn(n, p) {
		return p, true
	}
	if as := w.reassigned(n); as != nil && !slices.ContainsFunc(as.Rhs, func(e ast.Expr) bool { return w.rc.names(e, p.kept) }) {
		// The same run again is a retry: its own walk follows the new error.
		if as != w.at && !p.stated {
			w.report(as.Pos())
		}
		return p, true
	}
	p.kept = p.kept || w.keeps(n)
	return w.calls(n, p)
}

// keeps is whether n puts the error in a variable of made or texts.
func (w *unsaidWalk) keeps(n ast.Node) bool {
	as, ok := n.(*ast.AssignStmt)
	return ok && slices.ContainsFunc(as.Rhs, func(e ast.Expr) bool { return w.rc.names(e, false) }) &&
		slices.ContainsFunc(as.Lhs, func(lhs ast.Expr) bool {
			id, isID := lhs.(*ast.Ident)
			if !isID {
				return false
			}
			o := w.rc.pass.TypesInfo.ObjectOf(id)
			return w.rc.made[o] || w.rc.texts[o]
		})
}

// calls is the path after the calls in n, and whether one of them said the error.
func (w *unsaidWalk) calls(n ast.Node, p runPath) (runPath, bool) {
	said := false
	ast.Inspect(n, func(m ast.Node) bool {
		if _, lit := m.(*ast.FuncLit); lit {
			return false
		}
		call, ok := m.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := namedCallee(call)
		if slices.Contains(runErrorSayers, name) && slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
			return w.rc.names(a, p.kept) || p.kept && w.rc.holds(a, func(o types.Object) bool { return w.rc.texts[o] })
		}) {
			said = true
		}
		if p.set && slices.Contains(runErrorFailers, name) {
			p.stated = true
		}
		return true
	})
	return p, said
}

// returned is whether ret gives the error back, by name or as a named result of a bare return.
func (w *unsaidWalk) returned(ret *ast.ReturnStmt, p runPath) bool {
	if len(ret.Results) > 0 {
		return w.rc.names(ret, p.kept)
	}
	for o := range w.rc.results {
		if w.rc.isRunError(o, p.kept) {
			return true
		}
	}
	return false
}

// failure is whether ret hands the caller a failure on a path where the error was tested: an
// error of its own, or, after a failure was stated, no value or one that is not a success.
func (w *unsaidWalk) failure(ret *ast.ReturnStmt, p runPath) bool {
	if !p.set {
		return false
	}
	for _, r := range ret.Results {
		if isError(w.rc.pass.TypesInfo.TypeOf(r)) && !isNilIdent(r) {
			return true
		}
	}
	return p.stated && (len(ret.Results) == 0 || slices.ContainsFunc(ret.Results, notSuccess))
}

// notSuccess is whether e is written as a value that is not a success.
func notSuccess(e ast.Expr) bool {
	switch v := ast.Unparen(e).(type) {
	case *ast.Ident:
		return v.Name == "false" || strings.HasPrefix(v.Name, "Exit") && v.Name != "ExitOK"
	case *ast.SelectorExpr:
		return strings.HasPrefix(v.Sel.Name, "Exit") && v.Sel.Name != "ExitOK"
	case *ast.BasicLit:
		return v.Kind == token.INT && v.Value != "0"
	}
	return false
}

// stored is whether n puts the error outside a local variable, where the walk ends.
func (w *unsaidWalk) stored(n ast.Node, p runPath) bool {
	as, ok := n.(*ast.AssignStmt)
	return ok && w.rc.names(as, p.kept) && slices.ContainsFunc(as.Lhs, func(lhs ast.Expr) bool {
		_, local := lhs.(*ast.Ident)
		return !local
	})
}

// handedOn is whether n sends the error on a channel, or gives it to a function of this package
// that uses it and keeps what that function made of it.
func (w *unsaidWalk) handedOn(n ast.Node, p runPath) bool {
	if send, ok := n.(*ast.SendStmt); ok {
		return w.rc.names(send.Value, p.kept)
	}
	as, ok := n.(*ast.AssignStmt)
	if !ok || len(as.Rhs) != 1 {
		return false
	}
	call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	holds := func(a ast.Node) bool { return w.rc.names(a, p.kept) }
	return ok && !w.rc.kindTest(call, p.kept) && w.rc.inOwn(call, holds, func(m ast.Node, param types.Object) bool {
		id, isID := m.(*ast.Ident)
		return isID && w.rc.pass.TypesInfo.Uses[id] == param
	})
}

// reassigned is n when it gives the error variable a new value, else nil.
func (w *unsaidWalk) reassigned(n ast.Node) *ast.AssignStmt {
	as, ok := n.(*ast.AssignStmt)
	if !ok || !slices.ContainsFunc(as.Lhs, func(lhs ast.Expr) bool {
		id, isID := lhs.(*ast.Ident)
		return isID && w.rc.pass.TypesInfo.ObjectOf(id) == w.rc.err
	}) {
		return nil
	}
	return as
}
