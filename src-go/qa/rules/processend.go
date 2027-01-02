package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// ProcessEnd flags the error of a process's file asked only whether the path is missing.
var ProcessEnd = &analysis.Analyzer{
	Name: "project_process_end",
	Doc: `project_process_end flags a question whether an error means a missing path (errors.Is with
fs.ErrNotExist, os.ErrNotExist or ENOENT, os.IsNotExist, or a function that asks this of its
parameter) where the error comes from a file, a link or a listing under /proc/<pid>, and the
function never asks the same error for ESRCH.

A process may end between any two reads. Its folder is then gone (ENOENT), or the file opens and
the read says that there is no such process (ESRCH). Both mean that it ended. Code that asks for
the first alone takes the second for a failure (issue #797).

The read is os.ReadFile, os.Open, os.OpenFile, os.Readlink or os.ReadDir on a path that names
/proc and has a varying part, or fs.ReadFile, fs.ReadDir, fs.ReadLink or the Open method on a root
that is os.DirFS("/proc") or is called proc. The error is followed through variables, fmt.Errorf
with %w, errors.Join, and the functions that return it, in other packages too.

Not flagged: the process's own files (/proc/self, but not its threads), the machine's
(/proc/meminfo, /proc/sys), a name that is a constant, an error that is handed on or taken as any
failure, and a reader that gives one error for both ends.

Not caught: a root whose name says nothing, a read of a file opened earlier, an error returned by
name or through a field, an interface or a function value, one wrapped by a type of its own, and a
question asked in a function that got the error as a parameter from more than one kind of read.

How to fix: ask for both, errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH), in one
function that says "the process ended".`,
	Run:        perPass(runProcessEnd),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(processReadFact), new(endAskFact)},
}

const processEndMsg = "a process that ends also makes this read fail with ESRCH, and only a missing path is asked for (project_process_end): ask for both"

// procArg says which arguments of a call must be what for it to read a process's file: the index
// of the root, of the name under it and of the whole path, each noArg when it is settled.
type procArg struct{ Root, Name, Path int }

const noArg = -1

// settled is a read of a process's file whatever the arguments are.
var settled = procArg{noArg, noArg, noArg}

// processReadFact marks a function that returns the error of a process's file, when one of Reads
// holds for its arguments.
type processReadFact struct{ Reads []procArg }

func (*processReadFact) AFact() {}

func (*processReadFact) String() string { return "returns the error of a process's file" }

// endAskFact marks a function that asks its error parameter what it means.
type endAskFact struct{ Missing, Ended bool }

func (*endAskFact) AFact() {}

func (f *endAskFact) String() string {
	const missing, ended = "whether the path is missing", "whether the process ended"
	switch {
	case f.Missing && f.Ended:
		return "asks an error " + missing + " and " + ended
	case f.Missing:
		return "asks an error " + missing
	}
	return "asks an error " + ended
}

func runProcessEnd(pass *analysis.Pass) {
	var funcs []*endJudge
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				if fn, isFunc := pass.TypesInfo.Defs[fd.Name].(*types.Func); isFunc {
					funcs = append(funcs, newEndJudge(pass, fn, fd.Body))
				}
			}
		}
	}
	// Every question first: what a function hands on depends on what it has asked.
	untilSettled(funcs, (*endJudge).exportAsks)
	untilSettled(funcs, (*endJudge).exportReads)
	for _, j := range funcs {
		j.report()
	}
}

// untilSettled exports from every function until a round finds nothing new.
func untilSettled(funcs []*endJudge, export func(*endJudge) bool) {
	for changed := true; changed; {
		changed = false
		for _, j := range funcs {
			changed = export(j) || changed
		}
	}
}

// endJudge judges one function. sets holds each variable's assignments in source order.
type endJudge struct {
	pass *analysis.Pass
	fn   *types.Func
	body *ast.BlockStmt
	sets map[types.Object][]varSet
}

// varSet is one assignment: the value (for a call with several results, the call), and the block
// the assignment stands in.
type varSet struct {
	end   token.Pos
	value ast.Expr
	block ast.Node
}

func newEndJudge(pass *analysis.Pass, fn *types.Func, body *ast.BlockStmt) *endJudge {
	j := &endJudge{pass: pass, fn: fn, body: body, sets: map[types.Object][]varSet{}}
	var path []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			path = path[:len(path)-1]
			return true
		}
		path = append(path, n)
		if as, ok := n.(*ast.AssignStmt); ok {
			j.noteSets(as, innermostBlock(path))
		}
		return true
	})
	return j
}

// noteSets records what as gives each variable.
func (j *endJudge) noteSets(as *ast.AssignStmt, block ast.Node) {
	for i, lhs := range as.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok {
			continue
		}
		value := as.Rhs[0]
		if len(as.Rhs) == len(as.Lhs) {
			value = as.Rhs[i]
		}
		if obj := j.pass.TypesInfo.ObjectOf(id); obj != nil {
			j.sets[obj] = append(j.sets[obj], varSet{as.End(), value, block})
		}
	}
}

// innermostBlock is the innermost block or case of path.
func innermostBlock(path []ast.Node) ast.Node {
	for _, n := range slices.Backward(path) {
		switch n.(type) {
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			return n
		}
	}
	return path[0]
}

// reaching is every value obj may hold at pos: the last assignment that surely ran, and those
// after it that may have.
func (j *endJudge) reaching(obj types.Object, pos token.Pos) []ast.Expr {
	var out []ast.Expr
	for _, s := range slices.Backward(j.sets[obj]) {
		if s.end > pos {
			continue
		}
		out = append(out, s.value)
		if s.block.Pos() <= pos && pos < s.block.End() {
			break
		}
	}
	return out
}

// reads is the conditions under which e, looked at from pos, is the error of a process's file.
func (j *endJudge) reads(e ast.Expr, pos token.Pos) []procArg {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		var out []procArg
		for _, v := range j.reaching(j.pass.TypesInfo.ObjectOf(e), pos) {
			out = append(out, j.reads(v, v.Pos())...)
		}
		return out
	case *ast.CallExpr:
		return j.callReads(e)
	}
	return nil
}

// callReads is reads for a call: a reader of the standard library, a function marked by a fact,
// or a wrapper that keeps the error it is given.
func (j *endJudge) callReads(call *ast.CallExpr) []procArg {
	f := calledFunc(j.pass, call)
	if f == nil || f.Pkg() == nil {
		return nil
	}
	if keepsError(j.pass, f, call) {
		var out []procArg
		for _, arg := range call.Args {
			out = append(out, j.reads(arg, call.Pos())...)
		}
		return out
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && f.Name() == "Open" && len(call.Args) == 1 && !isPkgFunc(f, "os", "Open") {
		return j.combine(j.rootArg(sel.X, call.Pos()), j.nameArg(call.Args[0], call.Pos()), nil)
	}
	var out []procArg
	for _, need := range readerArgs(j.pass, f) {
		if arg, ok := j.resolve(need, call); ok {
			out = append(out, arg)
		}
	}
	return out
}

// readerArgs is what f's arguments must be for it to read a process's file.
func readerArgs(pass *analysis.Pass, f *types.Func) []procArg {
	switch f.Pkg().Path() {
	case "os":
		if slices.Contains([]string{"ReadFile", "Open", "OpenFile", "Readlink", "ReadDir"}, f.Name()) && isPkgFunc(f, "os", f.Name()) {
			return []procArg{{noArg, noArg, 0}}
		}
		return nil
	case "io/fs":
		if slices.Contains([]string{"ReadFile", "ReadDir", "ReadLink"}, f.Name()) && isPkgFunc(f, "io/fs", f.Name()) {
			return []procArg{{0, 1, noArg}}
		}
		return nil
	}
	var fact processReadFact
	if pass.ImportObjectFact(f, &fact) {
		return fact.Reads
	}
	return nil
}

// keepsError is whether call hands on the errors among its arguments, for errors.Is to find.
func keepsError(pass *analysis.Pass, f *types.Func, call *ast.CallExpr) bool {
	if isPkgFunc(f, "errors", "Join") {
		return true
	}
	if !isPkgFunc(f, "fmt", "Errorf") || len(call.Args) == 0 {
		return false
	}
	format := pass.TypesInfo.Types[call.Args[0]].Value
	return format != nil && format.Kind() == constant.String && strings.Contains(constant.StringVal(format), "%w")
}

// argState is what one argument says: whether it can be what a read needs, and the parameter of
// this function that decides it, or noArg when it is decided here.
type argState struct {
	ok    bool
	param int
}

var decided = &argState{true, noArg}

// resolve is need, said of call's arguments, in terms of this function's own parameters.
func (j *endJudge) resolve(need procArg, call *ast.CallExpr) (procArg, bool) {
	at := func(i int, state func(ast.Expr, token.Pos) *argState) *argState {
		switch {
		case i == noArg:
			return decided
		case i >= len(call.Args):
			return &argState{}
		}
		return state(call.Args[i], call.Pos())
	}
	out := j.combine(at(need.Root, j.rootArg), at(need.Name, j.nameArg), at(need.Path, j.pathArg))
	if len(out) == 0 {
		return procArg{}, false
	}
	return out[0], true
}

// combine is the one condition the three arguments make together, or none.
func (*endJudge) combine(root, name, path *argState) []procArg {
	if path == nil {
		path = decided
	}
	if !root.ok || !name.ok || !path.ok {
		return nil
	}
	return []procArg{{root.param, name.param, path.param}}
}

// param is the index of the parameter e names, or noArg.
func (j *endJudge) param(e ast.Expr) int {
	id, ok := ast.Unparen(e).(*ast.Ident)
	sig, isSig := j.fn.Type().(*types.Signature)
	if !ok || !isSig {
		return noArg
	}
	for i := range sig.Params().Len() {
		if j.pass.TypesInfo.Uses[id] == sig.Params().At(i) {
			return i
		}
	}
	return noArg
}

// rootArg is whether e is a file tree rooted at /proc.
func (j *endJudge) rootArg(e ast.Expr, pos token.Pos) *argState {
	e = ast.Unparen(e)
	if call, ok := e.(*ast.CallExpr); ok {
		if f := calledFunc(j.pass, call); isPkgFunc(f, "os", "DirFS") && len(call.Args) == 1 {
			return &argState{strings.TrimRight(j.text(call.Args[0], pos), "/") == "/proc", noArg}
		}
		return &argState{}
	}
	name := ""
	switch e := e.(type) {
	case *ast.Ident:
		name = e.Name
		for _, v := range j.reaching(j.pass.TypesInfo.ObjectOf(e), pos) {
			if j.rootArg(v, v.Pos()).ok {
				return decided
			}
		}
	case *ast.SelectorExpr:
		name = e.Sel.Name
	}
	if named := strings.ToLower(name); strings.HasPrefix(named, "proc") && !strings.HasPrefix(named, "process") {
		return decided
	}
	if i := j.param(e); i != noArg {
		return &argState{true, i}
	}
	return &argState{}
}

// nameArg is whether e, a name under /proc, is one of a process that is not this one.
func (j *endJudge) nameArg(e ast.Expr, pos token.Pos) *argState {
	if i := j.param(e); i != noArg {
		return &argState{true, i}
	}
	return &argState{ofAnother(j.text(e, pos)), noArg}
}

// pathArg is whether e is a path under /proc/<pid>.
func (j *endJudge) pathArg(e ast.Expr, pos token.Pos) *argState {
	if i := j.param(e); i != noArg {
		return &argState{true, i}
	}
	name, ok := strings.CutPrefix(j.text(e, pos), "/proc/")
	return &argState{ok && ofAnother(name), noArg}
}

// varying stands in text for a part of a path that is known only when the program runs.
const varying = "\x00"

// ofAnother is whether name, under /proc, is a process's: its first part varies, or it is a
// thread of this process whose number does.
func ofAnother(name string) bool {
	if task, own := strings.CutPrefix(name, "self/task/"); own {
		name = task
	}
	first, _, _ := strings.Cut(name, "/")
	return strings.Contains(first, varying)
}

// text is e as far as it is known: each part that is not a constant is varying.
func (j *endJudge) text(e ast.Expr, pos token.Pos) string {
	e = ast.Unparen(e)
	if v := j.pass.TypesInfo.Types[e].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v)
	}
	switch e := e.(type) {
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			return j.text(e.X, pos) + j.text(e.Y, pos)
		}
	case *ast.CallExpr:
		return j.callText(e, pos)
	case *ast.Ident:
		if values := j.reaching(j.pass.TypesInfo.ObjectOf(e), pos); len(values) == 1 {
			return j.text(values[0], values[0].Pos())
		}
	}
	return varying
}

// callText is text for a path put together by filepath.Join, path.Join or fmt.Sprintf.
func (j *endJudge) callText(call *ast.CallExpr, pos token.Pos) string {
	f := calledFunc(j.pass, call)
	switch {
	case isPkgFunc(f, "path/filepath", "Join"), isPkgFunc(f, "path", "Join"):
		parts := make([]string, 0, len(call.Args))
		for _, arg := range call.Args {
			parts = append(parts, strings.TrimRight(j.text(arg, pos), "/"))
		}
		return strings.Join(parts, "/")
	case isPkgFunc(f, "path/filepath", "Clean"), isPkgFunc(f, "path", "Clean"):
		return j.text(call.Args[0], pos)
	case isPkgFunc(f, "fmt", "Sprintf") && len(call.Args) > 0:
		return formatText(j.text(call.Args[0], pos), call.Args[1:], func(e ast.Expr) string { return j.text(e, pos) })
	}
	return varying
}

// formatText is format with each verb replaced by the text of its argument.
func formatText(format string, args []ast.Expr, text func(ast.Expr) string) string {
	var out strings.Builder
	for {
		before, after, found := strings.Cut(format, "%")
		out.WriteString(before)
		if !found || after == "" {
			return out.String()
		}
		end := strings.IndexFunc(after, func(r rune) bool { return !strings.ContainsRune("+-# 0123456789.", r) })
		switch {
		case end < 0:
			return out.String()
		case after[end] == '%':
			out.WriteString("%")
		case len(args) == 0:
			out.WriteString(varying)
		default:
			out.WriteString(text(args[0]))
			args = args[1:]
		}
		format = after[end+1:]
	}
}

// ask is one question put to an error. branch is what runs when the answer is yes, or nil when
// the question is not the condition of an if or a case.
type ask struct {
	at             token.Pos
	of             ast.Expr
	missing, ended bool
	branch         ast.Node
}

// asks is every question in the function, in source order.
func (j *endJudge) asks() []ask {
	var out []ask
	branches := yesBranches(j.body)
	ast.Inspect(j.body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		f := calledFunc(j.pass, call)
		if f == nil || f.Pkg() == nil || len(call.Args) == 0 {
			return true
		}
		q := ask{at: call.Pos(), of: call.Args[0], branch: branches[call]}
		var fact endAskFact
		switch {
		case isPkgFunc(f, "errors", "Is") && len(call.Args) == 2:
			q.missing, q.ended = j.meaning(call.Args[1])
		case isPkgFunc(f, "os", "IsNotExist"):
			q.missing = true
		case j.pass.ImportObjectFact(f, &fact):
			q.missing, q.ended = fact.Missing, fact.Ended
			for _, arg := range call.Args {
				if t := j.pass.TypesInfo.TypeOf(arg); t != nil && isErrorType(t) {
					q.of = arg
				}
			}
		}
		if q.missing || q.ended {
			out = append(out, q)
		}
		return true
	})
	return out
}

// yesBranches is, for each call in the condition of an if or a case, what runs when it is true.
// A call under a ! has none.
func yesBranches(body *ast.BlockStmt) map[*ast.CallExpr]ast.Node {
	out := map[*ast.CallExpr]ast.Node{}
	note := func(cond ast.Expr, branch ast.Node) {
		ast.Inspect(cond, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.UnaryExpr:
				return n.Op != token.NOT
			case *ast.CallExpr:
				out[n] = branch
			}
			return true
		})
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt:
			note(n.Cond, n.Body)
		case *ast.CaseClause:
			for _, e := range n.List {
				note(e, n)
			}
		}
		return true
	})
	return out
}

// meaning is what the error value e stands for.
func (j *endJudge) meaning(e ast.Expr) (missing, ended bool) {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		id = e.Sel
	case *ast.Ident:
		id = e
	default:
		return false, false
	}
	obj := j.pass.TypesInfo.Uses[id]
	if obj == nil || obj.Pkg() == nil {
		return false, false
	}
	switch obj.Pkg().Path() {
	case "io/fs", "os":
		return id.Name == "ErrNotExist", false
	case "syscall", "golang.org/x/sys/unix":
		return id.Name == "ENOENT", id.Name == "ESRCH"
	}
	return false, false
}

// exportAsks marks the function when it asks an error parameter what it means, and says whether
// that is new.
func (j *endJudge) exportAsks() bool {
	var fact endAskFact
	for _, q := range j.asks() {
		if j.param(q.of) != noArg {
			fact.Missing = fact.Missing || q.missing
			fact.Ended = fact.Ended || q.ended
		}
	}
	var old endAskFact
	if fact == (endAskFact{}) || !answersBool(j.fn) || (j.pass.ImportObjectFact(j.fn, &old) && old == fact) {
		return false
	}
	j.pass.ExportObjectFact(j.fn, &fact)
	return true
}

// answersBool is whether f's one result is a bool, as a question's is.
func answersBool(f *types.Func) bool {
	sig, ok := f.Type().(*types.Signature)
	return ok && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.Bool])
}

// exportReads marks the function when it returns the error of a process's file, and says whether
// that is new. An error the function has asked for ESRCH is one it has settled, but where the
// answer was yes.
func (j *endJudge) exportReads() bool {
	if !errorLast(j.fn) {
		return false
	}
	asked := j.asks()
	var found []procArg
	ast.Inspect(j.body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok || len(ret.Results) == 0 {
			return true
		}
		last := ret.Results[len(ret.Results)-1]
		if j.settledBefore(last, asked) {
			return true
		}
		for _, r := range j.reads(last, ret.Pos()) {
			if !slices.Contains(found, r) {
				found = append(found, r)
			}
		}
		return true
	})
	var old processReadFact
	if len(found) == 0 || (j.pass.ImportObjectFact(j.fn, &old) && slices.Equal(old.Reads, found)) {
		return false
	}
	j.pass.ExportObjectFact(j.fn, &processReadFact{found})
	return true
}

// settledBefore is whether an error that e hands on was asked for ESRCH earlier, and the answer
// was no: what is left of it then is no process that ended.
func (j *endJudge) settledBefore(e ast.Expr, asked []ask) bool {
	return slices.ContainsFunc(asked, func(q ask) bool {
		inBranch := q.branch != nil && q.branch.Pos() <= e.Pos() && e.Pos() < q.branch.End()
		return q.ended && q.at < e.Pos() && !inBranch && j.names(e, q.of)
	})
}

// names is whether e mentions the variable v.
func (j *endJudge) names(e, v ast.Expr) bool {
	id, ok := ast.Unparen(v).(*ast.Ident)
	if !ok {
		return false
	}
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if use, isIdent := n.(*ast.Ident); isIdent && j.pass.TypesInfo.Uses[use] == j.pass.TypesInfo.ObjectOf(id) {
			found = true
		}
		return !found
	})
	return found
}

// sameError is whether two questions are put to one variable that holds the same value.
func (j *endJudge) sameError(a, b ask) bool {
	x, isX := ast.Unparen(a.of).(*ast.Ident)
	y, isY := ast.Unparen(b.of).(*ast.Ident)
	if !isX || !isY || j.pass.TypesInfo.ObjectOf(x) != j.pass.TypesInfo.ObjectOf(y) {
		return false
	}
	obj := j.pass.TypesInfo.ObjectOf(x)
	return slices.Equal(j.reaching(obj, a.at), j.reaching(obj, b.at))
}

// report flags each question for a missing path alone, put to the error of a process's file.
func (j *endJudge) report() {
	asked := j.asks()
	for _, q := range asked {
		if !q.missing || q.ended || !slices.Contains(j.reads(q.of, q.at), settled) {
			continue
		}
		if !slices.ContainsFunc(asked, func(o ask) bool { return o.ended && j.sameError(o, q) }) {
			j.pass.Reportf(q.at, processEndMsg)
		}
	}
}
