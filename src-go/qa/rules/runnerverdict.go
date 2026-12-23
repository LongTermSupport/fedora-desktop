package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// procPkg is the qa module's process runner, whose Result carries a command's exit status in
// Code and the runner's own verdicts beside it (TimedOut, Leftover).
const procPkg = "qa/internal/proc"

// runnerVerdictMsg ends every finding with the rule's name and the fix.
const runnerVerdictMsg = " (project_runner_verdict_in_status): carry the runner's verdict in a field of its own, " +
	"judged before the child's status, and leave the status as the child gave it"

// RunnerVerdictInStatus forbids writing a runner's own verdict into a child's exit status.
var RunnerVerdictInStatus = &analysis.Analyzer{
	Name: "project_runner_verdict_in_status",
	Doc: `project_runner_verdict_in_status flags a process runner's own verdict about a run (a
process left over, a timeout, a kill, a start failure, the harness ending it) written into the
child's exit status, where a caller reads the status with the child tool's own meaning.

Issue #713: qa-changed's runCmd turned a semgrep run that exited 0 but left a process holding
its output into Code 1. For semgrep, 1 is "findings", so the check read the report, found it
clean and passed: the runner had killed a process and the check called it a pass. The status
now meant two things, and its reader (added later, in another function) knew one.

What it flags, in non-test files:

  - a write to the runner's status field outside the runner: proc.Result's Code (assignment,
    op-assignment, ++/--, or a composite literal naming Code) outside qa/internal/proc, and
    execx.Result's ExitCode and the Code of execx's Exit and ExitStatus outside execx;
  - a constant written into a status slot: a local variable, or a result of the function, that
    holds a child's exit status (an error type's Code field, proc.Result.Code,
    execx.Result.ExitCode, the Code of execx's Exit (Foreground) or ExitStatus (a started
    command's Wait), os.ProcessState.ExitCode(), or a function of this package or one it
    imports that returns such a status in that result) and elsewhere in the function is given
    a constant (124 for a bound, 127 for a start failure, a -1 sentinel, 1 for "ended"). A
    constant 0 is flagged only as the slot's default (status := 0, var status int), or inside a
    branch on a runner verdict (proc.Result's TimedOut or Leftover, context.DeadlineExceeded or
    Canceled, a context's Err or context.Cause) when no non-nil error is returned beside it:
    elsewhere a written 0 is the child's own success;
  - an ordered comparison (<, <=, >, >=) of proc.Result.Code or an error type's Code field, or
    of a local holding one, with a constant: the runner writes -1 there for a command killed by
    a signal, which every such bound reads as one of the tool's own statuses.

Calibration: two forms are flagged whichever paths follow them, because whether they carry the
hazard is decided by code the rule does not follow. A default 0 is flagged even where every
later branch overwrites it on each path that is not the child's own success (meta-deploy's
exec at the red commit), because one added branch makes it a pass no child reported. An
ordered comparison is flagged even where the kill's -1 lands on the failing side (git-prompt-
git's Code > 0 at the red commit), because the side is chosen by the runner's sentinel, not by
the reader.

Narrowings, each with why the hazard cannot arise in what it excludes:

  - a constant returned by a command's exit edge is not flagged when the edge holds no outcome
    of a run. An edge is a function, never a method, every use of which is a call whose result
    goes to os.Exit and nowhere else: os.Exit's argument, assigned to a local only os.Exit is
    given, returned straight by an edge, or passed by one straight through a generic call it
    returns whose constraint names no type (emit.Finish's code). Such a constant is about the
    command's own work (its usage, its lock), its only reader is whoever reads the command's
    exit, and that reader reads the command's documented contract. Every other constant is
    judged: one in a function that holds a run's outcome (a runner's result, a status field, a
    local holding a status, a call of a function that gives one), whose code stands beside the
    child's own whoever reads it, os.Exit(run()) included; one in a function whose result is
    also compared, handed on as a value, called by a function that is no edge, or exported to
    another package; one in a method, which an interface can call unseen; and an assignment to
    a local inside an edge;
  - a status computed from the child's signal (128+n, -n) is not flagged: it can be the
    runner's own kill (execx's Cancel sends SIGTERM, qa/internal/proc kills a timed-out group),
    but every reader in this repository treats a status above 128 or below 0 as stopped, never
    as a pass or an answer of the tool;
  - a 0 on an exec.ErrWaitDelay branch is not flagged: os/exec returns ErrWaitDelay only for a
    process that exited with a successful status, so the 0 is the child's own (whether a
    leftover shown beside it is dropped is issue #718's sibling class);
  - a test of the kill itself (status < 0, status >= 0), and an ordered comparison in an &&
    chain that tests the same error's Signal, decide the kill before the status is read.

Not caught: a status carried in a struct of the caller's own (checkResult{code: 1}), a map or a
channel; a verdict written as a computed value rather than a constant (code =
stop.ExitCode()); a status reached through a function value or an interface method, whose
callee the rule cannot name, so no fact reaches the caller; a status written as text (a
transcript line) and parsed elsewhere; a status converted to another type
(term.ExitCode(exit.Code)), whose conversion is not followed; a status given to another function
and returned by it (return emit.Finish(run(), 2, failed)), so a constant beside that call is not
judged; a constant moved into a helper that holds no outcome and is returned straight by a function
that does; an edge's result read by a generic call that converts it to any or calls a method of it;
and the same construct in bash, Python or JavaScript. An exit edge is known only in the package that calls os.Exit.

How to fix: give the runner's verdict a field of its own (Leftover, TimedOut, Ended, a
StartError), have every caller judge that field before the child's status, and leave the status
as the child gave it. A command that must report the verdict as an exit code of its own
translates it at its edge, from the field, not from the status, to a code the child cannot give
with another meaning: a command that passes semgrep's status on cannot use 1 or 2 for a timeout,
because its readers read those as semgrep's.`,
	Run:        perPass(runRunnerVerdict),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(statusResultFact)},
}

// statusResultFact marks a function whose results at Results hold a child's exit status.
type statusResultFact struct{ Results []int }

func (*statusResultFact) AFact() {}

func (f *statusResultFact) String() string {
	parts := make([]string, len(f.Results))
	for i, r := range f.Results {
		parts[i] = strconv.Itoa(r)
	}
	return "returns a child's exit status in result " + strings.Join(parts, ", ")
}

// verdictPass is one package's judgement: which functions return a status in which results,
// and which locals of each function hold one.
type verdictPass struct {
	pass    *analysis.Pass
	results map[*types.Func]map[int]bool
	locals  map[*ast.FuncDecl]map[types.Object]bool
	// edges is the functions whose result is only the command's exit code, exitCalls the names
	// that call one in an exit position, and dropped the functions with a reader elsewhere.
	edges     map[*types.Func]bool
	exitCalls map[*ast.Ident]bool
	dropped   map[*types.Func]bool
}

func runRunnerVerdict(pass *analysis.Pass) {
	v := &verdictPass{pass: pass, results: map[*types.Func]map[int]bool{}, locals: map[*ast.FuncDecl]map[types.Object]bool{}, dropped: map[*types.Func]bool{}}
	var files []*ast.File
	var decls []*ast.FuncDecl
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		files = append(files, f)
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				decls = append(decls, fd)
			}
		}
	}
	v.settle(decls)
	v.exitEdges(files, decls)
	for fn, rs := range v.results {
		// Only an exported function can be called from another package, where the fact is read.
		if fn.Exported() {
			pass.ExportObjectFact(fn, &statusResultFact{Results: slices.Sorted(mapKeys(rs))})
		}
	}
	inRunner := ownedBy(pass.Pkg.Path(), procPkg)
	inExecx := ownedBy(pass.Pkg.Path(), execxPkg)
	for _, fd := range decls {
		v.checkFunc(fd)
		v.checkFieldWrites(fd.Body, inRunner, inExecx)
		v.checkOrdered(fd)
	}
}

// mapKeys is m's keys, for sorting.
func mapKeys(m map[int]bool) func(func(int) bool) {
	return func(yield func(int) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// settle finds, to a fixed point, the locals holding a status in each function and the results
// each function returns one in; a function whose status result is returned straight from a call
// of another function of this package makes that result of the callee a status too.
func (v *verdictPass) settle(decls []*ast.FuncDecl) {
	for changed := true; changed; {
		changed = false
		for _, fd := range decls {
			if v.taintLocals(fd) {
				changed = true
			}
			if v.markResults(fd) {
				changed = true
			}
		}
	}
}

// exitEdges finds the functions whose result is only ever the command's exit code: each use of
// one is a call in an exit position (spreadEdges). A function used anywhere else (compared,
// called by a function that is no edge, handed on as a value), or exported to another package,
// has a reader that can take its result for the child's answer, so it is dropped, and so is
// what only it made an edge: the edges are found again without it until none is dropped. A
// method is always dropped, because a call through an interface does not name it.
func (v *verdictPass) exitEdges(files []*ast.File, decls []*ast.FuncDecl) {
	for _, fd := range decls {
		if fn := v.funcOf(fd); fn != nil && (fd.Recv != nil || fn.Exported() && v.pass.Pkg.Name() != "main") {
			v.dropped[fn] = true
		}
	}
	uses := v.funcUses(files)
	for again := true; again; {
		again = false
		v.edges, v.exitCalls = map[*types.Func]bool{}, map[*ast.Ident]bool{}
		v.spreadEdges(decls)
		for fn := range v.edges {
			if slices.ContainsFunc(uses[fn], func(id *ast.Ident) bool { return !v.exitCalls[id] }) {
				v.dropped[fn] = true
				again = true
			}
		}
	}
}

// funcUses is every name in files that refers to a function of this package, by function.
func (v *verdictPass) funcUses(files []*ast.File) map[*types.Func][]*ast.Ident {
	uses := map[*types.Func][]*ast.Ident{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if fn, isFunc := v.pass.TypesInfo.Uses[id].(*types.Func); isFunc && fn.Pkg() == v.pass.Pkg {
					uses[fn] = append(uses[fn], id)
				}
			}
			return true
		})
	}
	return uses
}

// spreadEdges marks each function whose call is os.Exit's argument, or is assigned to a local
// that is only given to os.Exit, and, to a fixed point, each one whose call an edge returns
// straight, or passes straight through a generic call it returns (emit.Finish's code).
// Conversions are seen through; a result an edge holds in a local before returning it is not an
// edge's, because the edge's own code decides the exit.
func (v *verdictPass) spreadEdges(decls []*ast.FuncDecl) {
	for _, fd := range decls {
		v.seedEdges(fd)
	}
	for changed := true; changed; {
		changed = false
		for _, fd := range decls {
			if !v.edges[v.funcOf(fd)] {
				continue
			}
			forEachReturn(fd.Body, func(ret *ast.ReturnStmt) {
				if len(ret.Results) == 1 && v.markReturnedEdges(ret.Results[0]) {
					changed = true
				}
			})
		}
	}
}

// seedEdges marks the functions whose result fd hands to os.Exit.
func (v *verdictPass) seedEdges(fd *ast.FuncDecl) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !isPkgFunc(calledFunc(v.pass, call), "os", "Exit") {
			return true
		}
		arg := v.unconvert(call.Args[0])
		if id, isIdent := arg.(*ast.Ident); isIdent {
			v.markEdgesAssignedTo(fd, v.pass.TypesInfo.Uses[id])
			return true
		}
		v.markEdgeCall(arg)
		return true
	})
}

// readBesideExit is whether fd reads its local obj anywhere but as os.Exit's argument.
func (v *verdictPass) readBesideExit(fd *ast.FuncDecl, obj types.Object) bool {
	notRead := map[*ast.Ident]bool{}
	allow := func(e ast.Expr) {
		if id, ok := v.unconvert(e).(*ast.Ident); ok {
			notRead[id] = true
		}
	}
	read := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
				for _, lhs := range n.Lhs {
					allow(lhs)
				}
			}
		case *ast.CallExpr:
			if len(n.Args) == 1 && isPkgFunc(calledFunc(v.pass, n), "os", "Exit") {
				allow(n.Args[0])
			}
		case *ast.Ident:
			read = read || v.pass.TypesInfo.Uses[n] == obj && !notRead[n]
		}
		return !read
	})
	return read
}

// markEdgesAssignedTo marks each function whose call fd assigns straight to obj, a local fd
// only gives to os.Exit.
func (v *verdictPass) markEdgesAssignedTo(fd *ast.FuncDecl, obj types.Object) {
	if obj == nil || v.readBesideExit(fd, obj) {
		return
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		lhs, rhs := assignedPairs(n)
		if len(lhs) != len(rhs) {
			return true
		}
		for i := range lhs {
			if identObject(v.pass, lhs[i]) == obj {
				v.markEdgeCall(v.unconvert(rhs[i]))
			}
		}
		return true
	})
}

// markReturnedEdges marks the function an edge's return calls, and each one called as an
// argument that call passes through; it reports a change.
func (v *verdictPass) markReturnedEdges(e ast.Expr) bool {
	e = v.unconvert(e)
	changed := v.markEdgeCall(e)
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return changed
	}
	for i, arg := range call.Args {
		if passesThrough(calledFunc(v.pass, call), i) {
			changed = v.markEdgeCall(v.unconvert(arg)) || changed
		}
	}
	return changed
}

// passesThrough is whether fn is generic, gives back a value of the type parameter its parameter
// i has, and that parameter's constraint names no type: no operator of fn can then read the value
// as a number.
func passesThrough(fn *types.Func, i int) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Results().Len() != 1 || i >= sig.Params().Len() {
		return false
	}
	result, ok := sig.Results().At(0).Type().(*types.TypeParam)
	return ok && types.Identical(sig.Params().At(i).Type(), result) && namesNoType(result.Constraint())
}

// namesNoType is whether neither a constraint nor one it embeds lists a type. A method it asks for
// can still read the value: a limit of the rule.
func namesNoType(constraint types.Type) bool {
	iface, ok := constraint.Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for embedded := range iface.EmbeddedTypes() {
		if !namesNoType(embedded) {
			return false
		}
	}
	return true
}

// markEdgeCall marks the function of this package e calls as an exit edge, and its name there
// as a use in an exit position; it reports whether the edge was new.
func (v *verdictPass) markEdgeCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(v.pass, call)
	if fn == nil || fn.Pkg() != v.pass.Pkg || v.dropped[fn] {
		return false
	}
	switch f := call.Fun.(type) {
	case *ast.Ident:
		v.exitCalls[f] = true
	case *ast.SelectorExpr:
		v.exitCalls[f.Sel] = true
	}
	if v.edges[fn] {
		return false
	}
	v.edges[fn] = true
	return true
}

// holdsOutcome is whether fd holds a runner's outcome of a run: a variable of a runner's result
// type, a status field, ProcessState.ExitCode, a local holding a status, or a call of a function
// that gives one. A constant fd returns then stands beside the child's own codes, whoever reads
// fd's result.
func (v *verdictPass) holdsOutcome(fd *ast.FuncDecl) bool {
	found := len(v.locals[fd]) > 0
	ast.Inspect(fd, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			obj, isVar := identObject(v.pass, n).(*types.Var)
			found = found || isVar && isOutcome(obj.Type())
		case *ast.SelectorExpr:
			found = found || v.isStatusField(n)
		case *ast.CallExpr:
			fn := calledFunc(v.pass, n)
			found = found || fn != nil && isExitCodeMethod(fn) || len(v.statusResults(n)) > 0
		}
		return !found
	})
	return found
}

// isOutcome is whether t is a type a runner gives a run's outcome in.
func isOutcome(t types.Type) bool {
	return isOwnedNamed(t, procPkg, resultType) || isOwnedNamed(t, execxPkg, resultType) ||
		isOwnedNamed(t, execxPkg, "Exit") || isOwnedNamed(t, execxPkg, "ExitStatus")
}

// unconvert is e with parentheses and type conversions taken off.
func (v *verdictPass) unconvert(e ast.Expr) ast.Expr {
	for {
		e = ast.Unparen(e)
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !v.pass.TypesInfo.Types[call.Fun].IsType() {
			return e
		}
		e = call.Args[0]
	}
}

// funcOf is fd's function object.
func (v *verdictPass) funcOf(fd *ast.FuncDecl) *types.Func {
	fn, ok := v.pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok {
		return nil
	}
	return fn
}

// addResult records result i of fn as a status; it reports whether that was new.
func (v *verdictPass) addResult(fn *types.Func, i int) bool {
	if fn == nil || v.results[fn][i] {
		return false
	}
	if v.results[fn] == nil {
		v.results[fn] = map[int]bool{}
	}
	v.results[fn][i] = true
	return true
}

// statusResults is the results of the function a call calls that hold a status: this package's
// own findings, or the fact an imported package exported.
func (v *verdictPass) statusResults(call *ast.CallExpr) map[int]bool {
	fn := calledFunc(v.pass, call)
	if fn == nil {
		return nil
	}
	if rs, ok := v.results[fn]; ok {
		return rs
	}
	var fact statusResultFact
	if fn.Pkg() != v.pass.Pkg && v.pass.ImportObjectFact(fn, &fact) {
		rs := map[int]bool{}
		for _, r := range fact.Results {
			rs[r] = true
		}
		return rs
	}
	return nil
}

// taintLocals extends the set of fd's locals that hold a status; it reports a change.
func (v *verdictPass) taintLocals(fd *ast.FuncDecl) bool {
	tainted := v.locals[fd]
	if tainted == nil {
		tainted = map[types.Object]bool{}
		v.locals[fd] = tainted
	}
	changed := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		for _, e := range v.statusTargets(n, tainted) {
			if obj := identObject(v.pass, e); obj != nil && !tainted[obj] {
				tainted[obj] = true
				changed = true
			}
		}
		return true
	})
	return changed
}

// statusTargets is the left sides n gives a status to: each one whose value holds a status, or
// the names a tuple call's status results land in.
func (v *verdictPass) statusTargets(n ast.Node, tainted map[types.Object]bool) []ast.Expr {
	lhs, rhs := assignedPairs(n)
	var out []ast.Expr
	if len(rhs) == 1 && len(lhs) > 1 {
		call, ok := ast.Unparen(rhs[0]).(*ast.CallExpr)
		if !ok {
			return nil
		}
		for _, i := range slices.Sorted(mapKeys(v.statusResults(call))) {
			if i < len(lhs) {
				out = append(out, lhs[i])
			}
		}
		return out
	}
	for i := range lhs {
		if i < len(rhs) && v.holdsStatus(rhs[i], tainted) {
			out = append(out, lhs[i])
		}
	}
	return out
}

// markResults records the results fd returns a status in, and the callees whose result fd
// returns straight on as a status; it reports a change.
func (v *verdictPass) markResults(fd *ast.FuncDecl) bool {
	fn := v.funcOf(fd)
	if fn == nil {
		return false
	}
	tainted := v.locals[fd]
	changed := false
	named := namedResults(v.pass, fd)
	for i, obj := range named {
		if tainted[obj] && v.addResult(fn, i) {
			changed = true
		}
	}
	forEachReturn(fd.Body, func(ret *ast.ReturnStmt) {
		changed = v.markReturn(fn, ret, tainted) || changed
	})
	return changed
}

// markReturn records the status results one return of fn gives; it reports a change.
func (v *verdictPass) markReturn(fn *types.Func, ret *ast.ReturnStmt, tainted map[types.Object]bool) bool {
	if len(ret.Results) == 1 {
		if call, ok := ast.Unparen(ret.Results[0]).(*ast.CallExpr); ok && resultCount(v.pass, call) > 1 {
			return v.passOn(fn, call, -1)
		}
	}
	changed := false
	for i, e := range ret.Results {
		if v.holdsStatus(e, tainted) && v.addResult(fn, i) {
			changed = true
		}
		if call, ok := ast.Unparen(e).(*ast.CallExpr); ok && v.results[fn][i] {
			changed = v.passOn(fn, call, i) || changed
		}
	}
	return changed
}

// passOn relates a call returned straight on by fn: the callee's status results are fn's (at i
// for a single-value call, at the same index for a tuple, at==-1), and fn's status results make
// the same results of a callee in this package a status too.
func (v *verdictPass) passOn(fn *types.Func, call *ast.CallExpr, at int) bool {
	changed := false
	for r := range v.statusResults(call) {
		target := r
		if at >= 0 {
			if r != 0 {
				continue
			}
			target = at
		}
		changed = v.addResult(fn, target) || changed
	}
	callee := calledFunc(v.pass, call)
	if callee == nil || callee.Pkg() != v.pass.Pkg {
		return changed
	}
	for r := range v.results[fn] {
		switch {
		case at < 0:
			changed = v.addResult(callee, r) || changed
		case r == at:
			changed = v.addResult(callee, 0) || changed
		}
	}
	return changed
}

// resultCount is how many values call gives.
func resultCount(pass *analysis.Pass, call *ast.CallExpr) int {
	if tuple, ok := pass.TypesInfo.TypeOf(call).(*types.Tuple); ok {
		return tuple.Len()
	}
	return 1
}

// namedResults is fd's result variables, by index, when they are named.
func namedResults(pass *analysis.Pass, fd *ast.FuncDecl) map[int]types.Object {
	out := map[int]types.Object{}
	if fd.Type.Results == nil {
		return out
	}
	i := 0
	for _, field := range fd.Type.Results.List {
		if len(field.Names) == 0 {
			i++
			continue
		}
		for _, name := range field.Names {
			if obj := pass.TypesInfo.Defs[name]; obj != nil {
				out[i] = obj
			}
			i++
		}
	}
	return out
}

// forEachReturn calls fn for each return of body that is not inside a function literal.
func forEachReturn(body *ast.BlockStmt, fn func(*ast.ReturnStmt)) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			fn(n)
		}
		return true
	})
}

// holdsStatus is whether e is a child's exit status: a read of a status field, a call of
// ProcessState.ExitCode, a single-value call of a status function, or a local holding one.
func (v *verdictPass) holdsStatus(e ast.Expr, tainted map[types.Object]bool) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		return v.isStatusField(e)
	case *ast.Ident:
		return tainted[v.pass.TypesInfo.Uses[e]]
	case *ast.CallExpr:
		if fn := calledFunc(v.pass, e); fn != nil && isExitCodeMethod(fn) {
			return true
		}
		return resultCount(v.pass, e) == 1 && v.statusResults(e)[0]
	}
	return false
}

// isStatusField is whether sel reads a child's exit status field: an error type's Code,
// proc.Result's Code, or one of execx's status fields.
func (v *verdictPass) isStatusField(sel *ast.SelectorExpr) bool {
	return isErrorCodeField(v.pass, sel) || isResultField(v.pass, sel, procPkg, "Code") || v.isExecxStatusField(sel)
}

// resultType is the name a runner gives the struct a run's outcome is carried in.
const resultType = "Result"

// isResultField is whether sel selects field of the runner result declared in owner.
func isResultField(pass *analysis.Pass, sel *ast.SelectorExpr, owner, field string) bool {
	return isOwnedField(pass, sel, owner, resultType, field)
}

// isOwnedField is whether sel selects field of the named type typeName declared in owner.
func isOwnedField(pass *analysis.Pass, sel *ast.SelectorExpr, owner, typeName, field string) bool {
	s, ok := pass.TypesInfo.Selections[sel]
	if !ok || s.Kind() != types.FieldVal || s.Obj().Name() != field {
		return false
	}
	return isOwnedNamed(s.Recv(), owner, typeName)
}

// isOwnedNamed is whether t (or what it points to) is the named type typeName declared in owner.
func isOwnedNamed(t types.Type, owner, typeName string) bool {
	if ptr, isPtr := t.(*types.Pointer); isPtr {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == typeName && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), owner)
}

// isExitCodeMethod is whether fn is os.ProcessState's ExitCode (reached through exec.ExitError
// too).
func isExitCodeMethod(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil || fn.Name() != "ExitCode" || fn.Pkg() == nil || fn.Pkg().Path() != "os" {
		return false
	}
	return isOwnedNamedStd(sig.Recv().Type(), "os", "ProcessState")
}

// isOwnedNamedStd is whether t (or what it points to) is the standard library's pkg.typeName.
func isOwnedNamedStd(t types.Type, pkg, typeName string) bool {
	if ptr, isPtr := t.(*types.Pointer); isPtr {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Name() == typeName && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == pkg
}

// checkFunc reports each constant fd writes into a status slot.
func (v *verdictPass) checkFunc(fd *ast.FuncDecl) {
	fn := v.funcOf(fd)
	tainted := v.locals[fd]
	// An exit edge's constants are the command's documented contract, which the readers of its
	// exit read, unless the edge holds the runner's outcome itself.
	spared := v.edges[fn] && !v.holdsOutcome(fd)
	var stack []ast.Node
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		stack = append(stack, n)
		switch n := n.(type) {
		case *ast.AssignStmt:
			v.checkAssign(n, tainted, stack)
		case *ast.ValueSpec:
			v.checkVarSpec(n, tainted, stack)
		case *ast.ReturnStmt:
			if !spared {
				v.checkReturn(fn, n, stack)
			}
		}
		return true
	})
}

// checkAssign judges each value an assignment gives a local holding a status.
func (v *verdictPass) checkAssign(n *ast.AssignStmt, tainted map[types.Object]bool, stack []ast.Node) {
	if len(n.Lhs) != len(n.Rhs) {
		return
	}
	for i, lhs := range n.Lhs {
		if tainted[identObject(v.pass, lhs)] {
			v.judgeConstant(n.Rhs[i], n.Tok == token.DEFINE, stack, false)
		}
	}
}

// checkVarSpec judges a var declaration of a local holding a status: no value is a 0 default.
func (v *verdictPass) checkVarSpec(n *ast.ValueSpec, tainted map[types.Object]bool, stack []ast.Node) {
	for i, name := range n.Names {
		switch {
		case !tainted[v.pass.TypesInfo.Defs[name]]:
		case len(n.Values) == 0:
			v.pass.Reportf(name.Pos(), "%s defaults to 0, a status no child gave, before it holds a child's exit status"+runnerVerdictMsg, name.Name)
		case len(n.Values) == len(n.Names):
			v.judgeConstant(n.Values[i], true, stack, false)
		}
	}
}

// checkReturn judges each value a return gives a status result of fn.
func (v *verdictPass) checkReturn(fn *types.Func, n *ast.ReturnStmt, stack []ast.Node) {
	if fn == nil || len(v.results[fn]) == 0 {
		return
	}
	besideErr := returnsError(v.pass, n)
	for i, e := range n.Results {
		if v.results[fn][i] {
			v.judgeConstant(e, false, stack, besideErr)
		}
	}
}

// returnsError is whether ret's last result is an error other than the nil literal.
func returnsError(pass *analysis.Pass, ret *ast.ReturnStmt) bool {
	if len(ret.Results) == 0 {
		return false
	}
	last := ret.Results[len(ret.Results)-1]
	if id, ok := ast.Unparen(last).(*ast.Ident); ok && id.Name == "nil" {
		return false
	}
	t := pass.TypesInfo.TypeOf(last)
	return t != nil && types.Identical(t, types.Universe.Lookup("error").Type())
}

// judgeConstant reports e when it is a constant written into a status slot: any constant but
// 0, and 0 as the slot's default or in a branch on a runner verdict with no error beside it.
func (v *verdictPass) judgeConstant(e ast.Expr, isDefault bool, stack []ast.Node, besideErr bool) {
	tv, ok := v.pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return
	}
	if !constant.Compare(tv.Value, token.EQL, constant.MakeInt64(0)) {
		v.pass.Reportf(e.Pos(), "%s, a value the runner decided, written where a child's exit status is held"+runnerVerdictMsg, tv.Value.ExactString())
		return
	}
	switch {
	case isDefault:
		v.pass.Reportf(e.Pos(), "a status that starts at 0, a success no child reported, before it holds a child's exit status"+runnerVerdictMsg)
	case !besideErr && v.inVerdictBranch(stack):
		v.pass.Reportf(e.Pos(), "0, a success no child reported, written for a run the runner judged"+runnerVerdictMsg)
	}
}

// inVerdictBranch is whether the innermost node of stack sits in the body of an if or a case
// whose condition reads a runner verdict.
func (v *verdictPass) inVerdictBranch(stack []ast.Node) bool {
	for i := len(stack) - 2; i >= 0; i-- {
		child := stack[i+1]
		switch n := stack[i].(type) {
		case *ast.IfStmt:
			if (child == n.Body || child == n.Else) && v.readsVerdict(n.Cond) {
				return true
			}
		case *ast.CaseClause:
			if stmt, isStmt := child.(ast.Stmt); isStmt && slices.Contains(n.Body, stmt) && slices.ContainsFunc(n.List, v.readsVerdict) {
				return true
			}
		}
	}
	return false
}

// readsVerdict is whether e reads a runner's verdict about a run.
func (v *verdictPass) readsVerdict(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			if isResultField(v.pass, n, procPkg, "TimedOut") || isResultField(v.pass, n, procPkg, "Leftover") {
				found = true
			}
		case *ast.Ident:
			if obj, ok := v.pass.TypesInfo.Uses[n].(*types.Var); ok && obj.Pkg() != nil && isVerdictVar(obj.Pkg().Path(), obj.Name()) {
				found = true
			}
		case *ast.CallExpr:
			if fn := calledFunc(v.pass, n); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "context" && (fn.Name() == "Err" || fn.Name() == "Cause") {
				found = true
			}
		}
		return !found
	})
	return found
}

// isVerdictVar is whether pkg.name is a runner's verdict: a context's end. exec.ErrWaitDelay is
// not one for a 0: os/exec returns it only for a process that exited with a successful status,
// so a 0 written on its branch is the child's own.
func isVerdictVar(pkg, name string) bool {
	return pkg == "context" && (name == "DeadlineExceeded" || name == "Canceled")
}

// checkFieldWrites reports each write of the runner's status field outside the runner.
func (v *verdictPass) checkFieldWrites(body *ast.BlockStmt, inRunner, inExecx bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				v.reportFieldWrite(lhs, inRunner, inExecx)
			}
		case *ast.IncDecStmt:
			v.reportFieldWrite(n.X, inRunner, inExecx)
		case *ast.CompositeLit:
			v.checkResultLiteral(n, inRunner, inExecx)
		}
		return true
	})
}

// reportFieldWrite reports e when it is the runner's status field, written outside the runner.
func (v *verdictPass) reportFieldWrite(e ast.Expr, inRunner, inExecx bool) {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return
	}
	if !inRunner && isResultField(v.pass, sel, procPkg, "Code") || !inExecx && v.isExecxStatusField(sel) {
		v.pass.Reportf(sel.Pos(), "the runner's exit status rewritten outside the runner"+runnerVerdictMsg)
	}
}

// isExecxStatusField is whether sel selects a status field of execx's: Result's ExitCode, or the
// Code of Exit (Foreground) or ExitStatus (a started command's Wait).
func (v *verdictPass) isExecxStatusField(sel *ast.SelectorExpr) bool {
	return isResultField(v.pass, sel, execxPkg, "ExitCode") ||
		isOwnedField(v.pass, sel, execxPkg, "Exit", "Code") || isOwnedField(v.pass, sel, execxPkg, "ExitStatus", "Code")
}

// checkResultLiteral reports a runner's result built outside the runner with its status set.
func (v *verdictPass) checkResultLiteral(n *ast.CompositeLit, inRunner, inExecx bool) {
	t := v.pass.TypesInfo.TypeOf(n)
	field := ""
	switch {
	case t == nil:
		return
	case !inRunner && isOwnedNamed(t, procPkg, resultType):
		field = "Code"
	case !inExecx && isOwnedNamed(t, execxPkg, resultType):
		field = "ExitCode"
	case !inExecx && (isOwnedNamed(t, execxPkg, "Exit") || isOwnedNamed(t, execxPkg, "ExitStatus")):
		field = "Code"
	default:
		return
	}
	for _, elt := range n.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok && isIdentNamed(kv.Key, field) {
			v.pass.Reportf(kv.Pos(), "an exit status set on the runner's result outside the runner"+runnerVerdictMsg)
		}
	}
}

// isIdentNamed is whether e is the identifier name.
func isIdentNamed(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// checkOrdered reports each ordered comparison of a status that holds -1 for a killed command.
func (v *verdictPass) checkOrdered(fd *ast.FuncDecl) {
	direct := v.killedLocals(fd)
	signalled := map[ast.Node]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		be, ok := n.(*ast.BinaryExpr)
		if !ok {
			return true
		}
		if be.Op == token.LAND {
			v.markSignalGuarded(be, signalled)
			return true
		}
		if !isOrdered(be.Op) || signalled[be] || v.testsKill(be) {
			return true
		}
		if v.isKilled(be.X, direct) && v.isConst(be.Y) || v.isKilled(be.Y, direct) && v.isConst(be.X) {
			v.pass.Reportf(be.Pos(), "an exit status compared by order, where the runner's -1 for a killed command reads as one of the tool's own statuses"+runnerVerdictMsg)
		}
		return true
	})
}

// isOrdered is whether op is <, <=, > or >=.
func isOrdered(op token.Token) bool {
	return op == token.LSS || op == token.LEQ || op == token.GTR || op == token.GEQ
}

// testsKill is whether be asks whether the status is the kill's -1 itself: status < 0 or
// status >= 0 (either operand order).
func (v *verdictPass) testsKill(be *ast.BinaryExpr) bool {
	isZero := func(e ast.Expr) bool {
		tv, ok := v.pass.TypesInfo.Types[e]
		return ok && tv.Value != nil && constant.Compare(tv.Value, token.EQL, constant.MakeInt64(0))
	}
	switch {
	case isZero(be.Y):
		return be.Op == token.LSS || be.Op == token.GEQ
	case isZero(be.X):
		return be.Op == token.GTR || be.Op == token.LEQ
	}
	return false
}

// markSignalGuarded marks the ordered comparisons of an && chain that also tests the Signal of
// the error whose Code they compare: there the kill is decided first and Code is the exit's own.
func (v *verdictPass) markSignalGuarded(chain *ast.BinaryExpr, signalled map[ast.Node]bool) {
	var operands []ast.Expr
	var flatten func(e ast.Expr)
	flatten = func(e ast.Expr) {
		if be, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && be.Op == token.LAND {
			flatten(be.X)
			flatten(be.Y)
			return
		}
		operands = append(operands, ast.Unparen(e))
	}
	flatten(chain)
	guarded := map[string]bool{}
	for _, e := range operands {
		ast.Inspect(e, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Signal" {
				guarded[types.ExprString(sel.X)] = true
			}
			return true
		})
	}
	for _, e := range operands {
		be, ok := e.(*ast.BinaryExpr)
		if !ok || !isOrdered(be.Op) {
			continue
		}
		for _, side := range []ast.Expr{be.X, be.Y} {
			if sel, isSel := ast.Unparen(side).(*ast.SelectorExpr); isSel && guarded[types.ExprString(sel.X)] && isErrorCodeField(v.pass, sel) {
				signalled[be] = true
			}
		}
	}
}

// killedLocals is fd's locals assigned straight from a status the runner sets to -1 for a kill.
func (v *verdictPass) killedLocals(fd *ast.FuncDecl) map[types.Object]bool {
	direct := map[types.Object]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		lhs, rhs := assignedPairs(n)
		if len(lhs) != len(rhs) {
			return true
		}
		for i := range lhs {
			sel, ok := ast.Unparen(rhs[i]).(*ast.SelectorExpr)
			if obj := identObject(v.pass, lhs[i]); ok && obj != nil && v.isKilledField(sel) {
				direct[obj] = true
			}
		}
		return true
	})
	return direct
}

// isKilled is whether e reads a status the runner sets to -1 for a kill, or a local holding one.
func (v *verdictPass) isKilled(e ast.Expr, direct map[types.Object]bool) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		return v.isKilledField(e)
	case *ast.Ident:
		return direct[v.pass.TypesInfo.Uses[e]]
	}
	return false
}

// isConst is whether e is a constant.
func (v *verdictPass) isConst(e ast.Expr) bool {
	tv, ok := v.pass.TypesInfo.Types[e]
	return ok && tv.Value != nil
}

// isKilledField is whether sel reads a status the runner sets to -1 for a command a signal
// killed: proc.Result's Code or an error type's Code.
func (v *verdictPass) isKilledField(sel *ast.SelectorExpr) bool {
	return isResultField(v.pass, sel, procPkg, "Code") || isErrorCodeField(v.pass, sel)
}
