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
	Doc: `project_run_error_unsaid flags, outside test files, a call of the kit's execx runner (Run,
Foreground, or execx.Combined) from which some path reaches the function's end with the run's error
unsaid: not returned, not of a kind the path tested for, and not said.

The caller takes what the function answers for the command's own answer, when the command gave
none. The error counts whichever of Stdout, Stderr and the exit code is read, and also when none is:
a check that did not run is no pass.

RIGHT, on every path:
 - return the error, bare or wrapped;
 - test its kind (errors.Is, errors.As, execx.ExitedNonZero, or a function of the package that does)
   and return or say every other kind: naming one kind and letting the rest fall through is a finding,
   and so is an execx.ExitError taken for the command's own exit, which a command killed by a signal
   gives too, unless something hangs on how it ended: execx.ExitedNonZero of the same error, or the
   exit error's Signal or Code (not whether the code is zero: it never is), in a condition, a switch or
   what the function returns, or put in a field. One only printed settles nothing;
 - say it in a normal run: through fmt, log, a file, the kit's Printer, or a function of the package
   whose body does so with it on every path. One that writes only under a debug flag does not;
 - after testing the error itself, state a failure and end in one: an error, a non-zero exit, false.
A first source that is absent may be left quietly for a second one; one that failed in another way
is said first.

A function of the package is judged by what its body does with the error it is given, never by its
name: what it returns holds the error only when it does so on every path. A copy, a text or a list of
errors holds it only on a path that put it there. The rule stops where the error is stored outside a
local variable or sent on a channel: that code answers for it from there. A caller of a function that
hands the runner's error on is not judged. Its neighbours: project_command_failure_dropped judges a
run whose error is discarded outright, project_error_folded_to_absence an error turned into "not
there", and project_runner_verdict_dropped the qa runner's verdict fields.`,
	Run:        perPass(runRunErrorUnsaid),
	ResultType: noResultType,
}

const runErrorMessage = "a command's run whose error is neither returned, handled by its kind, nor said where the path ends at line %d: the answer there is taken for the command's own (project_run_error_unsaid)"

// runErrorFailers are the names of the writers whose call states a failure; the body of one must say
// what it is given.
var runErrorFailers = []string{"fail", "failf", "failErr", "badf", "errLine", "warn", "warnf", "problem", "logError", "failed", "probeFailed", "previewFailed"}

// objects is a set of variables.
type objects map[types.Object]bool

// errorDuty is what a walk asks of every path.
type errorDuty int

const (
	// dutyAnswer: the error is returned, handled by its kind or said, or the path ends in a failure.
	dutyAnswer errorDuty = iota
	// dutyGive is dutyAnswer asked of a function given the error, whose result then holds it.
	dutyGive
	// dutySay: the error is said, or of a kind the path tested for.
	dutySay
)

// errorParam is one parameter of a function of the package, and what is asked of it.
type errorParam struct {
	fn    *types.Func
	index int
	duty  errorDuty
}

// runErrorPkg is the package judged: its functions, and what each does with an error it is given.
type runErrorPkg struct {
	pass  *analysis.Pass
	decls map[*types.Func]*ast.FuncDecl
	does  map[errorParam]bool
	// ends is whether a function of the package asks why the context it is given ended.
	ends map[*types.Func]bool
}

// runCall is one error followed through one function, and the variables that say something of it.
type runCall struct {
	*runErrorPkg

	err  types.Object
	duty errorDuty
	body *ast.BlockStmt
	// made are the errors, lists of errors and records made from it, texts the strings, lists of them
	// and text buffers, oks the results of a kind test.
	made, texts, oks objects
	// ends are the errors that say why a context ended.
	ends objects
	// results are the function's named results.
	results objects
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
	rc *runCall
	// at is the run, nil for a walk of a function given the error.
	at   *ast.AssignStmt
	seen map[runVisit]bool
	// unsaid is where the first path that failed ended, and found whether one did.
	unsaid token.Pos
	found  bool
}

func runRunErrorUnsaid(pass *analysis.Pass) {
	k := &runErrorPkg{pass: pass, decls: declsByFunc(pass), does: map[errorParam]bool{}, ends: map[*types.Func]bool{}}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch fn := n.(type) {
			case *ast.FuncDecl:
				if fn.Body != nil {
					k.judge(fn.Type, fn.Body)
				}
			case *ast.FuncLit:
				k.judge(fn.Type, fn.Body)
			}
			return true
		})
	}
}

func pathsOf(body *ast.BlockStmt) *cfg.CFG {
	return cfg.New(body, func(call *ast.CallExpr) bool { return namedCallee(call) != "panic" })
}

// judge reports each run of one function that has a path on which its error is unsaid.
func (k *runErrorPkg) judge(sig *ast.FuncType, body *ast.BlockStmt) {
	graph := pathsOf(body)
	for _, b := range graph.Blocks {
		if !b.Live {
			continue
		}
		for i, n := range b.Nodes {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				continue
			}
			err := k.runError(as)
			if err == nil {
				continue
			}
			w := &unsaidWalk{rc: k.following(err, dutyAnswer, sig, body), at: as, seen: map[runVisit]bool{}}
			w.block(b, i+1, runPath{})
			if w.found {
				k.pass.Reportf(as.Pos(), runErrorMessage, k.pass.Fset.Position(w.unsaid).Line)
			}
		}
	}
}

// runError is the variable as puts a run's error in, or nil.
func (k *runErrorPkg) runError(as *ast.AssignStmt) types.Object {
	if len(as.Rhs) != 1 || len(as.Lhs) != 2 {
		return nil
	}
	call, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok || !isExecxRun(k.callee(call)) {
		return nil
	}
	errID, ok := as.Lhs[1].(*ast.Ident)
	if !ok || errID.Name == "_" {
		return nil
	}
	return k.pass.TypesInfo.ObjectOf(errID)
}

// following is err followed through the function of sig and body.
func (k *runErrorPkg) following(err types.Object, duty errorDuty, sig *ast.FuncType, body *ast.BlockStmt) *runCall {
	rc := &runCall{
		runErrorPkg: k, err: err, duty: duty, body: body,
		made: objects{}, texts: objects{}, oks: objects{}, ends: objects{}, results: objects{},
	}
	if sig.Results != nil {
		for _, field := range sig.Results.List {
			for _, name := range field.Names {
				rc.results[k.pass.TypesInfo.ObjectOf(name)] = true
			}
		}
	}
	rc.follow(body)
	return rc
}

func (k *runErrorPkg) callee(call *ast.CallExpr) *types.Func { return calledOrigin(k.pass, call) }

// calledOrigin is the function call calls, or nil. typeutil.Callee, not calledFunc: that one does
// not see a call with its type argument written.
func calledOrigin(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok {
		return nil
	}
	return fn.Origin()
}

// param is where call's argument i goes in fn: the last parameter takes every one after it.
func param(fn *types.Func, i int) int { return min(i, fn.Signature().Params().Len()-1) }

// every is whether fn, a function of the package, does its duty by argument i on every path.
func (k *runErrorPkg) every(fn *types.Func, i int, duty errorDuty) bool {
	decl := k.decls[fn]
	if decl == nil || decl.Body == nil {
		return false
	}
	key := errorParam{fn, param(fn, i), duty}
	if does, known := k.does[key]; known {
		return does
	}
	// A function that only calls itself does nothing with the error.
	k.does[key] = false
	rc := k.following(fn.Signature().Params().At(key.index), duty, decl.Type, decl.Body)
	w := &unsaidWalk{rc: rc, seen: map[runVisit]bool{}}
	w.block(pathsOf(decl.Body).Blocks[0], 0, runPath{})
	k.does[key] = !w.found
	return !w.found
}

// isExecxRun is whether fn runs a command through the kit's execx and gives its error back.
func isExecxRun(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && strings.HasSuffix(fn.Pkg().Path(), "/execx") &&
		(fn.Name() == "Run" || fn.Name() == "Combined" || fn.Name() == "Foreground")
}

// follow finds the variables made from the error: an error, a record, a text, a kind test's ok.
func (rc *runCall) follow(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if aside := rc.writtenAside(call); aside != nil {
				rc.note(rc.texts, aside)
			}
			return true
		}
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		switch {
		case len(as.Rhs) == 1 && len(as.Lhs) == 2 && rc.kindTest(as.Rhs[0], true):
			rc.note(rc.oks, as.Lhs[1])
			rc.note(rc.made, as.Lhs[0])
		case len(as.Lhs) != len(as.Rhs):
			for _, lhs := range as.Lhs {
				rc.madeFrom(lhs, as.Rhs[0])
			}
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

// madeFrom notes lhs when rhs makes an error, a record or a text from the error.
func (rc *runCall) madeFrom(lhs, rhs ast.Expr) {
	t := rc.pass.TypesInfo.TypeOf(lhs)
	if t == nil || !rc.tells(rhs, true) {
		return
	}
	if list, ok := t.Underlying().(*types.Slice); ok {
		t = list.Elem()
	}
	basic, isBasic := t.Underlying().(*types.Basic)
	switch {
	case isError(t):
		rc.note(rc.made, lhs)
	case isBasic && basic.Info()&types.IsString != 0:
		rc.note(rc.texts, lhs)
	case !isBasic:
		rc.note(rc.made, lhs)
	}
}

// writtenAside is the local buffer call writes the error into, or nil.
func (rc *runCall) writtenAside(call *ast.CallExpr) ast.Expr {
	from, writes := textArgs(rc.callee(call))
	if !writes || from != 1 || len(call.Args) < 2 || !rc.isBuffer(call.Args[0]) ||
		!slices.ContainsFunc(call.Args[1:], func(a ast.Expr) bool { return rc.names(a, true) }) {
		return nil
	}
	if held := holder(call.Args[0]); held != nil {
		return held
	}
	return nil
}

// holder is the variable e names, or whose field, element or target it is; nil when e starts
// from no variable, such as a call.
func holder(e ast.Expr) *ast.Ident {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return x
		case *ast.UnaryExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		default:
			return nil
		}
	}
}

// shown is whether what is written to w leaves the function: w is no buffer, or, in the function the
// run is in, a buffer its caller gave: neither one of its own variables nor one of a package's, nor
// a field of such a one.
func (rc *runCall) shown(w ast.Expr) bool {
	if !rc.isBuffer(w) {
		return true
	}
	if rc.duty != dutyAnswer || isDiscard(w) {
		return false
	}
	id := holder(w)
	if id == nil {
		return true
	}
	o := rc.pass.TypesInfo.Uses[id]
	if _, imported := o.(*types.PkgName); imported {
		return false
	}
	return o != nil && o.Parent() != rc.pass.Pkg.Scope() && (o.Pos() < rc.body.Pos() || o.Pos() > rc.body.End())
}

func isDiscard(w ast.Expr) bool {
	sel, ok := ast.Unparen(w).(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Discard"
}

// isBuffer is whether w holds what is written to it, and shows it to nobody.
func (rc *runCall) isBuffer(w ast.Expr) bool {
	if isDiscard(w) {
		return true
	}
	t := rc.pass.TypesInfo.TypeOf(w)
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	return isNamed(t, "strings", "Builder") || isNamed(t, "bytes", "Buffer")
}

// textArgs is the first argument of the text fn writes where a normal run shows it, and whether fn
// is one of those writers of the standard library or the kit.
func textArgs(fn *types.Func) (int, bool) {
	if fn == nil || fn.Pkg() == nil {
		return 0, false
	}
	name, method := fn.Name(), fn.Signature().Recv() != nil
	switch path := fn.Pkg().Path(); {
	case path == "fmt" && strings.HasPrefix(name, "Print"),
		path == "log" && (strings.HasPrefix(name, "Print") || strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Panic")),
		path == "os" && method && (name == "Write" || name == "WriteString"):
		return 0, true
	case path == "fmt" && strings.HasPrefix(name, "Fprint"),
		path == "io" && name == "WriteString",
		strings.HasSuffix(path, "/term") && method && name == "Print":
		return 1, true
	}
	return 0, false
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
	return isKindTest(rc.callee(call)) && (!rc.anyExit(call) || rc.settlesEnd(rc.body, rc.isError))
}

// isError is whether e names the error, or one made from it.
func (rc *runCall) isError(e ast.Expr) bool { return rc.names(e, true) }

// anyExit is whether call tests for an execx.ExitError, which a command killed by a signal gives too.
func (rc *runCall) anyExit(call *ast.CallExpr) bool {
	t := rc.pass.TypesInfo.TypeOf(call)
	if tuple, ok := t.(*types.Tuple); ok && tuple.Len() > 0 {
		t = tuple.At(0).Type()
	} else if len(call.Args) == 2 {
		t = rc.pass.TypesInfo.TypeOf(call.Args[1])
	}
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	return exitTypeName(t) == "ExitError"
}

// exitAsk is the question how the command of one error ended, as one function asks it.
type exitAsk struct {
	rc *runCall
	// same is whether an expression is the error the question is about.
	same func(ast.Expr) bool
	// exits are the variables its exit error is put in, codes its code, answers what tells how it ended.
	exits, codes, answers objects
}

// settlesEnd is whether body tells the command's own exit from its end by a signal, and something
// hangs on it: the answer of execx.ExitedNonZero, or the exit error's Signal or Code, stands in a
// condition, a switch or what body returns, or is put in a field.
func (rc *runCall) settlesEnd(body *ast.BlockStmt, same func(ast.Expr) bool) bool {
	a := &exitAsk{rc: rc, same: same, exits: objects{}, codes: objects{}, answers: objects{}}
	ast.Inspect(body, a.learn)
	return someNode(body, a.settles)
}

// learn notes the variables n puts the exit error, its code, or an answer in.
func (a *exitAsk) learn(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.CallExpr:
		if len(n.Args) == 2 && isPkgFunc(a.rc.callee(n), "errors", "As") && a.same(n.Args[0]) {
			if ref, ok := ast.Unparen(n.Args[1]).(*ast.UnaryExpr); ok {
				a.rc.note(a.exits, ref.X)
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			if len(n.Lhs) == len(n.Rhs) {
				a.keep(lhs, n.Rhs[i])
			} else {
				a.keepExit(lhs, n.Rhs[0])
			}
		}
	}
	return true
}

// keepExit notes lhs when a call given the error puts its exit error there.
func (a *exitAsk) keepExit(lhs, rhs ast.Expr) {
	call, ok := ast.Unparen(rhs).(*ast.CallExpr)
	if ok && exitTypeName(a.rc.pass.TypesInfo.TypeOf(lhs)) == "ExitError" && slices.ContainsFunc(call.Args, a.same) {
		a.rc.note(a.exits, lhs)
	}
}

func (a *exitAsk) keep(lhs, rhs ast.Expr) {
	a.keepExit(lhs, rhs)
	switch {
	case a.isCode(rhs):
		a.rc.note(a.codes, lhs)
	case a.asks(rhs):
		a.rc.note(a.answers, lhs)
	}
}

// settles is whether something hangs on how the command ended at n.
func (a *exitAsk) settles(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.IfStmt:
		return a.asks(n.Cond)
	case *ast.SwitchStmt:
		return n.Tag != nil && a.asks(n.Tag)
	case *ast.CaseClause:
		return slices.ContainsFunc(n.List, a.asks)
	case *ast.ReturnStmt:
		return slices.ContainsFunc(n.Results, a.asks)
	case *ast.KeyValueExpr:
		return a.asks(n.Value)
	case *ast.AssignStmt:
		return len(n.Lhs) == len(n.Rhs) && slices.ContainsFunc(n.Lhs, func(lhs ast.Expr) bool {
			_, isField := lhs.(*ast.SelectorExpr)
			return isField && a.asks(n.Rhs[slices.Index(n.Lhs, lhs)])
		})
	}
	return false
}

// asks is whether the value of e tells how the command ended.
func (a *exitAsk) asks(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BinaryExpr:
			if a.codeAgainstZero(n) {
				return false
			}
		case *ast.CallExpr:
			fn := a.rc.callee(n)
			found = found || isKindTest(fn) && fn.Name() == "ExitedNonZero" && a.same(n.Args[0])
		case *ast.Ident:
			found = found || a.answers[a.rc.pass.TypesInfo.Uses[n]] || a.isCode(n)
		case *ast.SelectorExpr:
			found = found || a.isCode(n) || a.reads(n, "Signal")
		}
		return !found
	})
	return found
}

// codeAgainstZero is whether e asks if the code is zero: it never is, of a killed command either.
func (a *exitAsk) codeAgainstZero(e *ast.BinaryExpr) bool {
	zero := func(x ast.Expr) bool {
		v := a.rc.pass.TypesInfo.Types[x].Value
		return v != nil && v.ExactString() == "0"
	}
	return (e.Op == token.EQL || e.Op == token.NEQ) && (a.isCode(e.X) && zero(e.Y) || a.isCode(e.Y) && zero(e.X))
}

// isCode is whether e is the exit error's code, or a variable it was put in.
func (a *exitAsk) isCode(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && a.codes[a.rc.pass.TypesInfo.Uses[id]] || a.reads(e, "Code")
}

// reads is whether e reads the named field of the exit error.
func (a *exitAsk) reads(e ast.Expr, field string) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != field {
		return false
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	return ok && a.exits[a.rc.pass.TypesInfo.Uses[id]]
}

// isKindTest is whether fn is one of the tests of an error's kind of the standard library or execx.
func isKindTest(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || fn.Signature().Recv() != nil {
		return false
	}
	name := fn.Name()
	switch path := fn.Pkg().Path(); {
	case path == "errors":
		return name == "Is" || name == "As" || name == "AsType"
	case path == "os":
		return strings.HasPrefix(name, "Is") && name != "IsPathSeparator"
	case strings.HasSuffix(path, "/execx"):
		return name == "ExitedNonZero" || name == "IsNotInstalled"
	}
	return false
}

// ownTest is whether call gives the error to a function of the package judged that itself tests
// its kind on that parameter.
func (rc *runCall) ownTest(call *ast.CallExpr, kept bool) bool {
	return rc.inOwn(call, func(a ast.Node) bool { return rc.names(a, kept) }, func(m ast.Node, given types.Object) bool {
		test, ok := m.(*ast.CallExpr)
		if !ok || len(test.Args) == 0 || !isKindTest(rc.callee(test)) {
			return false
		}
		isGiven := func(e ast.Expr) bool {
			id, isID := ast.Unparen(e).(*ast.Ident)
			return isID && rc.pass.TypesInfo.Uses[id] == given
		}
		return isGiven(test.Args[0]) &&
			(!rc.anyExit(test) || rc.settlesEnd(rc.decls[rc.callee(call)].Body, isGiven) || rc.settlesEnd(rc.body, rc.isError))
	})
}

// isRecord is whether e is a variable holding a record made from the error, one that is no error.
func (rc *runCall) isRecord(e ast.Expr, kept bool) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok || !rc.isRunError(rc.pass.TypesInfo.Uses[id], kept) {
		return false
	}
	t := rc.pass.TypesInfo.TypeOf(id)
	_, isStruct := t.Underlying().(*types.Struct)
	return isStruct && !isError(t)
}

// recordTest is whether call asks a record made from the error by a method that reads it.
func (rc *runCall) recordTest(call *ast.CallExpr, kept bool) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !rc.isRecord(sel.X, kept) {
		return false
	}
	decl := rc.decls[rc.callee(call)]
	if decl == nil || decl.Recv == nil || len(decl.Recv.List) == 0 || len(decl.Recv.List[0].Names) == 0 {
		return false
	}
	recv := rc.pass.TypesInfo.Defs[decl.Recv.List[0].Names[0]]
	return rc.decides(decl.Body, func(n ast.Node) bool {
		return rc.holds(n, func(o types.Object) bool { return o == recv })
	})
}

// decides is whether what asks accepts settles something in body: it stands in a condition or in
// what body returns, itself or through a variable it was put in.
func (rc *runCall) decides(body *ast.BlockStmt, asks func(ast.Node) bool) bool {
	answers := objects{}
	asked := func(e ast.Expr) bool {
		return e != nil && (asks(e) || rc.holds(e, func(o types.Object) bool { return answers[o] }))
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok && slices.ContainsFunc(as.Rhs, asked) {
			for _, l := range as.Lhs {
				rc.note(answers, l)
			}
		}
		return true
	})
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.IfStmt:
			found = found || asked(s.Cond)
		case *ast.SwitchStmt:
			found = found || asked(s.Tag)
		case *ast.CaseClause:
			found = found || slices.ContainsFunc(s.List, asked)
		case *ast.ReturnStmt:
			found = found || slices.ContainsFunc(s.Results, asked)
		}
		return !found
	})
	return found
}

// someNode is whether is holds of some node of n.
func someNode(n ast.Node, is func(ast.Node) bool) bool {
	found := false
	ast.Inspect(n, func(m ast.Node) bool {
		found = found || m != nil && is(m)
		return !found
	})
	return found
}

// inOwn is whether call gives an argument that picks accepts to a function of the package judged,
// where a node does holds of, with that argument's parameter, decides something.
func (rc *runCall) inOwn(call *ast.CallExpr, picks func(ast.Node) bool, does func(ast.Node, types.Object) bool) bool {
	fn := rc.callee(call)
	decl := rc.decls[fn]
	if fn == nil || decl == nil || decl.Body == nil {
		return false
	}
	params := fn.Signature().Params()
	for i, a := range call.Args {
		if i >= params.Len() || !picks(a) {
			continue
		}
		asks := func(m ast.Node) bool { return does(m, params.At(i)) }
		if rc.decides(decl.Body, func(n ast.Node) bool { return someNode(n, asks) }) {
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
// package judged that answers with an error.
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
	return isError(rc.pass.TypesInfo.TypeOf(call)) && rc.asksEnd(call)
}

// asksEnd is whether call gives a context alone to a function of the package judged that asks why
// it ended, by itself or through another such function.
func (rc *runCall) asksEnd(call *ast.CallExpr) bool {
	return rc.asksEndFrom(call, map[*types.Func]bool{})
}

// asksEndFrom is asksEnd inside one question, which has looked into the functions in seen. A no is
// kept only for the function the question began with: one found on the way may rest on a function
// not yet read to its end.
func (rc *runCall) asksEndFrom(call *ast.CallExpr, seen map[*types.Func]bool) bool {
	fn := rc.callee(call)
	if fn == nil || len(call.Args) != 1 || seen[fn] {
		return false
	}
	if asks, known := rc.runErrorPkg.ends[fn]; known {
		return asks
	}
	first := len(seen) == 0
	seen[fn] = true
	asks := rc.inOwn(call, func(ast.Node) bool { return true }, func(m ast.Node, given types.Object) bool {
		if rc.asksContext(m, given) {
			return true
		}
		inner, ok := m.(*ast.CallExpr)
		if !ok || len(inner.Args) != 1 {
			return false
		}
		id, isID := ast.Unparen(inner.Args[0]).(*ast.Ident)
		return isID && rc.pass.TypesInfo.Uses[id] == given && rc.asksEndFrom(inner, seen)
	})
	if asks || first {
		rc.runErrorPkg.ends[fn] = asks
	}
	return asks
}

// isRunError is whether o is the error or, once the error was kept, an error made from it.
func (rc *runCall) isRunError(o types.Object, kept bool) bool {
	return o == rc.err || kept && rc.made[o]
}

// names is whether n holds the error or, once it was kept, an error made from it.
func (rc *runCall) names(n ast.Node, kept bool) bool {
	return rc.holds(n, func(o types.Object) bool { return rc.isRunError(o, kept) })
}

// holds is whether n holds one of the variables is accepts. An argument to a function of the package
// counts when that function gives it back or says it.
func (rc *runCall) holds(n ast.Node, is func(types.Object) bool) bool {
	found := false
	ast.Inspect(n, func(m ast.Node) bool {
		switch e := m.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			fn := rc.callee(e)
			if rc.decls[fn] == nil {
				return !found
			}
			found = found || rc.holds(e.Fun, is)
			for i, a := range e.Args {
				found = found || rc.holds(a, is) && rc.every(fn, i, dutyGive)
			}
			return false
		case *ast.Ident:
			obj := rc.pass.TypesInfo.Uses[e]
			found = found || obj != nil && is(obj)
		}
		return !found
	})
	return found
}

// tells is whether e holds the error or, once it was kept, an error or a text made from it.
func (rc *runCall) tells(e ast.Node, kept bool) bool {
	return rc.names(e, kept) || kept && rc.holds(e, func(o types.Object) bool { return rc.texts[o] })
}

// runVerdict is what a condition's value says of the error.
type runVerdict struct {
	// handled: it is nil, or of the kind the test names.
	handled bool
	// set: it is not nil.
	set bool
	// ended: the run's context had ended, which is a failure stated.
	ended bool
	// endNamed: ended, and the test names which end it was.
	endNamed bool
}

func bothSay(x, y runVerdict) runVerdict {
	return runVerdict{x.handled && y.handled, x.set && y.set, x.ended && y.ended, x.endNamed && y.endNamed}
}

func eitherSays(x, y runVerdict) runVerdict {
	return runVerdict{x.handled || y.handled, x.set || y.set, x.ended || y.ended, x.endNamed || y.endNamed}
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
	if e.Op != token.EQL && e.Op != token.NEQ {
		return runVerdict{}
	}
	if !isNilIdent(e.Y) {
		sel, ok := ast.Unparen(e.X).(*ast.SelectorExpr)
		asked := ok && value == (e.Op == token.EQL) && rc.isRecord(sel.X, kept)
		return runVerdict{handled: asked, set: asked}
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
	if rc.kindTest(e, kept) || rc.ownTest(e, kept) || rc.recordTest(e, kept) {
		return runVerdict{handled: true, set: true}
	}
	if isPkgFunc(rc.callee(e), "errors", "Is") && len(e.Args) == 2 && rc.contextError(e.Args[0]) {
		return runVerdict{set: true, ended: true, endNamed: true}
	}
	return runVerdict{}
}

func (w *unsaidWalk) report(end token.Pos) {
	if !w.found {
		w.found, w.unsaid = true, end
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
		w.report(b.Stmt.End())
	}
	for _, s := range b.Succs {
		w.block(s, 0, p)
	}
}

// branch follows the two edges of cond, the true one first, where the error is not handled.
func (w *unsaidWalk) branch(b *cfg.Block, cond ast.Expr, p runPath) {
	for j, s := range b.Succs {
		v := w.rc.says(cond, j == 0, p.kept)
		// A function given a set error that names its context's end has named the error's kind.
		named := v.endNamed && p.set && w.rc.duty == dutyGive
		if v.handled || named || p.kept && w.rc.emptyList(cond, j == 0) {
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
		if _, said := w.calls(n, p); !said && (w.rc.duty == dutySay || !w.returned(ret, p) && !w.failure(ret, p)) {
			w.report(ret.Pos())
		}
		return p, true
	}
	if w.handedOn(n, p) {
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
	if st, ok := n.(*ast.ExprStmt); ok {
		call, isCall := ast.Unparen(st.X).(*ast.CallExpr)
		return isCall && w.rc.writtenAside(call) != nil
	}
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
		said = said || w.rc.saidBy(call, p.kept)
		p.stated = p.stated || p.set && w.rc.statesFailure(call)
		return true
	})
	return p, said
}

// saidBy is whether call shows the error in a normal run.
func (rc *runCall) saidBy(call *ast.CallExpr, kept bool) bool {
	tells := func(a ast.Expr) bool { return rc.tells(a, kept) }
	if builtin, ok := typeutil.Callee(rc.pass.TypesInfo, call).(*types.Builtin); ok {
		return builtin.Name() == "panic" && slices.ContainsFunc(call.Args, tells)
	}
	fn := rc.callee(call)
	if from, writes := textArgs(fn); writes && len(call.Args) > from {
		return (from == 0 || rc.shown(call.Args[0])) && slices.ContainsFunc(call.Args[from:], tells)
	}
	for i, a := range call.Args {
		if tells(a) && rc.every(fn, i, dutySay) {
			return true
		}
	}
	return false
}

// statesFailure is whether call is one of the package's writers of failures, and says its text.
func (rc *runCall) statesFailure(call *ast.CallExpr) bool {
	fn := rc.callee(call)
	if fn == nil || !slices.Contains(runErrorFailers, fn.Name()) {
		return false
	}
	for i := range call.Args {
		if rc.every(fn, i, dutySay) {
			return true
		}
	}
	return false
}

// returned is whether ret gives back the error or what was made of it, by name or as a named result
// of a bare return. Outside a function that is given the error, whether there is one is no answer.
func (w *unsaidWalk) returned(ret *ast.ReturnStmt, p runPath) bool {
	if len(ret.Results) > 0 {
		return slices.ContainsFunc(ret.Results, func(r ast.Expr) bool {
			t := w.rc.pass.TypesInfo.TypeOf(r)
			basic, isBasic := t.Underlying().(*types.Basic)
			isTest := isBasic && basic.Info()&types.IsBoolean != 0
			return w.rc.tells(r, p.kept) && (!isTest || w.rc.duty == dutyGive)
		})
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

// handedOn is whether n puts the error outside a local variable or sends it on a channel, where the
// walk ends.
func (w *unsaidWalk) handedOn(n ast.Node, p runPath) bool {
	switch s := n.(type) {
	case *ast.SendStmt:
		return w.rc.tells(s.Value, p.kept)
	case *ast.AssignStmt:
		return slices.ContainsFunc(s.Rhs, func(e ast.Expr) bool { return w.rc.tells(e, p.kept) }) &&
			slices.ContainsFunc(s.Lhs, func(lhs ast.Expr) bool {
				_, local := lhs.(*ast.Ident)
				return !local
			})
	}
	return false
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
