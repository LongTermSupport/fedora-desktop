package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// RecordFailureUnread flags a record whose value is read and whose failure is not.
var RecordFailureUnread = &analysis.Analyzer{
	Name: "project_record_failure_unread",
	Doc: `project_record_failure_unread flags, outside test files, a record whose value a function reads
without asking the field that holds its failure, wherever the record came from: a call, a parameter,
a field or variable another function filled, a list, a map.

A record holds a failure when one of its fields is an error, or when the package puts an error in
one (as itself or in a text). The function has asked when it reads that field, or calls a method
that does, and uses the answer; a function of the package it hands the record to is judged the same
way. Handing the whole record to anything else counts as asking: another package's function, a method
of an interface, a function held in a variable. A copy is followed. A type that is an error itself is
not judged. A method that reads its own receiver is judged where it is called.

The ask may stand anywhere in the function: the order is not judged.

A type is no answer but an object that notes failures as it goes (a printer, a session) when one of its
own methods puts its failure in through a pointer, or the failure field's address is taken. One held by pointer is not
judged where another function filled it.

A list's item or a map's is judged where it is read. Another package's exported fields and functions are
judged as this package's are, once that package was read in the same run.

Not caught: a package not read in the run, whose functions are taken to ask and whose types to be
answers; a failure used without telling the person or the caller; an item written in two ways, taken
for two.

How to fix: ask for the failure and use the answer, or read the value through a method that gives it
only when there is no failure.`,
	Run:        perPass(runRecordFailureUnread),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(notesFailuresFact), new(holdsFailureFact), new(unaskedFact)},
}

// notesFailuresFact marks a type that notes failures as it goes, for the packages that use it.
type notesFailuresFact struct{}

func (*notesFailuresFact) AFact() {}

func (*notesFailuresFact) String() string { return "notes failures as it goes" }

// holdsFailureFact marks a field its package puts a failure's words in.
type holdsFailureFact struct{}

func (*holdsFailureFact) AFact() {}

func (*holdsFailureFact) String() string { return "holds a failure" }

// receiverParam is the place of a method's receiver among what it is given.
const receiverParam = -1

// unaskedParam is a record a function is given and does not ask, and whether it reads a value of it.
type unaskedParam struct {
	Index int
	Value bool
}

// unaskedFact marks a function that does not ask every record it is given.
type unaskedFact struct{ Params []unaskedParam }

func (*unaskedFact) AFact() {}

func (*unaskedFact) String() string { return "does not ask a record it is given" }

const recordUnreadMsg = "%s is read and its failure (%s) is not asked for in this function (project_record_failure_unread): a value beside a failure is no answer"

// recordUse is what code does with a record: reads a value of it, asks for its failure.
type recordUse struct{ value, asked bool }

func (u recordUse) and(v recordUse) recordUse {
	return recordUse{value: u.value || v.value, asked: u.asked || v.asked}
}

// recordAt is where a record is kept: a variable, or a field reached from one.
type recordAt struct {
	root types.Object
	path string
}

// recordFailures is the package judged: which fields hold a failure, and which functions ask.
type recordFailures struct {
	pass *analysis.Pass
	// fields are the fields of this package's types an error is put in.
	fields map[types.Object]bool
	// words are the variables an error's words are put in.
	words map[types.Object]bool
	// objects are the types that note failures as they go: see learnObject and learnLent.
	objects map[types.Object]bool
	decls   map[*types.Func]*ast.FuncDecl
	// given is what a function of the package does with a record, by the parameter it comes in.
	given map[types.Object]recordUse
}

// recordScan follows records through one function's body.
type recordScan struct {
	*recordFailures
	body *ast.BlockStmt
	// records, and the variables asked holds an ask's answer in, are being followed, so a copy of a
	// copy ends.
	records map[recordAt]bool
	asked   map[types.Object]bool
}

func runRecordFailureUnread(pass *analysis.Pass) {
	k := &recordFailures{
		pass: pass, fields: map[types.Object]bool{}, objects: map[types.Object]bool{},
		decls: declsByFunc(pass), given: map[types.Object]recordUse{}, words: map[types.Object]bool{},
	}
	for known := -1; known < len(k.words); {
		known = len(k.words)
		k.eachFile(k.learnWords)
	}
	k.eachFile(k.learn)
	for fn, decl := range k.decls {
		if decl.Body != nil {
			k.learnObject(fn, decl)
			ast.Inspect(decl.Body, k.learnLent)
		}
	}
	for obj := range k.objects {
		if obj != nil && obj.Pkg() == pass.Pkg {
			pass.ExportObjectFact(obj, new(notesFailuresFact))
		}
	}
	k.export()
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				k.judge(fd.Body)
			}
		}
	}
}

// eachFile calls visit with every node of the package's files but its tests.
func (k *recordFailures) eachFile(visit func(ast.Node) bool) {
	for _, f := range k.pass.Files {
		if !isTestFile(k.pass, f) {
			ast.Inspect(f, visit)
		}
	}
}

// export tells the packages that use this one which exported fields hold a failure's words, and which
// exported functions do not ask the record they are given.
func (k *recordFailures) export() {
	for f := range k.fields {
		if f != nil && f.Exported() && f.Pkg() == k.pass.Pkg {
			k.pass.ExportObjectFact(f, new(holdsFailureFact))
		}
	}
	for fn, decl := range k.decls {
		if decl.Body == nil || !fn.Exported() {
			continue
		}
		var quiet unaskedFact
		k.addUnasked(&quiet, receiverParam, fn.Signature().Recv(), decl)
		for i := range fn.Signature().Params().Len() {
			k.addUnasked(&quiet, i, fn.Signature().Params().At(i), decl)
		}
		if len(quiet.Params) > 0 {
			k.pass.ExportObjectFact(fn, &quiet)
		}
	}
}

// addUnasked adds p, which comes in at i, to quiet when it is a record decl does not ask.
func (k *recordFailures) addUnasked(quiet *unaskedFact, i int, p *types.Var, decl *ast.FuncDecl) {
	if p == nil || k.failureOf(p.Type()) == nil {
		return
	}
	if use := k.does(p, decl); !use.asked {
		quiet.Params = append(quiet.Params, unaskedParam{Index: i, Value: use.value})
	}
}

// elsewhere is what fn, a function of another package, does with the record that comes in at i. One
// nothing is known of is taken to ask.
func (k *recordFailures) elsewhere(fn *types.Func, i int) recordUse {
	var quiet unaskedFact
	if k.pass.ImportObjectFact(fn, &quiet) {
		for _, p := range quiet.Params {
			if p.Index == i {
				return recordUse{value: p.Value}
			}
		}
	}
	return recordUse{asked: true}
}

// holds is whether f is known to hold a failure's words.
func (k *recordFailures) holds(f *types.Var) bool {
	return k.fields[f] || f.Pkg() != k.pass.Pkg && k.pass.ImportObjectFact(f, new(holdsFailureFact))
}

func (k *recordFailures) scan(body *ast.BlockStmt) *recordScan {
	return &recordScan{recordFailures: k, body: body, records: map[recordAt]bool{}, asked: map[types.Object]bool{}}
}

// learnWords records each variable n puts an error's words in.
func (k *recordFailures) learnWords(n ast.Node) bool {
	into, from := putsInto(n)
	if len(into) != len(from) {
		return true
	}
	for i, lhs := range into {
		id, ok := lhs.(*ast.Ident)
		if !ok || isErrorType(k.pass.TypesInfo.TypeOf(from[i])) || !k.holdsError(from[i]) {
			continue
		}
		if v, isVar := k.pass.TypesInfo.ObjectOf(id).(*types.Var); isVar {
			k.words[v] = true
		}
	}
	return true
}

// learn records each field n puts an error in.
func (k *recordFailures) learn(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		if len(n.Lhs) != len(n.Rhs) {
			return true
		}
		for i, lhs := range n.Lhs {
			if sel, ok := lhs.(*ast.SelectorExpr); ok && k.holdsError(n.Rhs[i]) {
				k.fields[k.pass.TypesInfo.Uses[sel.Sel]] = true
			}
		}
	case *ast.CompositeLit:
		k.learnLiteral(n)
	}
	return true
}

// learnObject records the type fn is a method of when fn puts a failure in its receiver, reached
// through a pointer: one put in a copy is not noted by the value fn is called on.
func (k *recordFailures) learnObject(fn *types.Func, decl *ast.FuncDecl) {
	if decl.Recv == nil || len(decl.Recv.List[0].Names) == 0 {
		return
	}
	recv := k.pass.TypesInfo.Defs[decl.Recv.List[0].Names[0]]
	puts := someNode(decl.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		return ok && slices.ContainsFunc(as.Lhs, func(lhs ast.Expr) bool {
			id, isID := k.failureField(lhs).(*ast.Ident)
			if !isID || recv == nil || k.pass.TypesInfo.Uses[id] != recv {
				return false
			}
			sel, isSel := ast.Unparen(lhs).(*ast.SelectorExpr)
			return isSel && k.pass.TypesInfo.Selections[sel].Indirect()
		})
	})
	if puts {
		k.objects[typeNameOf(fn.Signature().Recv().Type())] = true
	}
}

// learnLent records the type whose failure field's address n takes: whoever has the address puts a
// failure in later.
func (k *recordFailures) learnLent(n ast.Node) bool {
	if ref, ok := n.(*ast.UnaryExpr); ok && ref.Op == token.AND {
		if of := k.failureField(ref.X); of != nil {
			k.objects[typeNameOf(k.pass.TypesInfo.TypeOf(of))] = true
		}
	}
	return true
}

// failureField is what e reads a failure's field of, or nil when e is no such field.
func (k *recordFailures) failureField(e ast.Expr) ast.Expr {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	field, ok := k.pass.TypesInfo.Uses[sel.Sel].(*types.Var)
	if !ok || !field.IsField() || !k.holds(field) && !isErrorType(field.Type()) {
		return nil
	}
	return ast.Unparen(sel.X)
}

// typeNameOf is the name t, or what it points to, is declared by, or nil.
func typeNameOf(t types.Type) types.Object {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil
	}
	return named.Obj()
}

// learnLiteral records each field a struct's literal puts an error in, by name or by place.
func (k *recordFailures) learnLiteral(lit *ast.CompositeLit) {
	s := structOf(k.pass.TypesInfo.TypeOf(lit))
	if s == nil {
		return
	}
	for i, elt := range lit.Elts {
		kv, keyed := elt.(*ast.KeyValueExpr)
		if !keyed {
			if k.holdsError(elt) {
				k.fields[s.Field(i)] = true
			}
			continue
		}
		if id, isID := kv.Key.(*ast.Ident); isID && k.holdsError(kv.Value) {
			k.fields[k.pass.TypesInfo.Uses[id]] = true
		}
	}
}

// structOf is the struct t is, or points to, or nil.
func structOf(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	return s
}

// holdsError is whether e is an error, or a text one is written in.
func (k *recordFailures) holdsError(e ast.Expr) bool {
	t := k.pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	if isErrorType(t) {
		return true
	}
	basic, ok := t.Underlying().(*types.Basic)
	return ok && basic.Info()&types.IsString != 0 && someNode(e, func(n ast.Node) bool {
		x, isExpr := n.(ast.Expr)
		if !isExpr {
			return false
		}
		if id, isID := x.(*ast.Ident); isID && k.words[k.pass.TypesInfo.Uses[id]] {
			return true
		}
		of := k.pass.TypesInfo.TypeOf(x)
		return of != nil && isErrorType(of)
	})
}

// failureOf is the field of t that holds its failure, or nil when t is no such record.
func (k *recordFailures) failureOf(t types.Type) *types.Var {
	if t == nil || types.Implements(t, errorInterface()) {
		return nil
	}
	s := structOf(t)
	if s == nil || s.NumFields() < 2 {
		return nil
	}
	for f := range s.Fields() {
		if isErrorType(f.Type()) || k.holds(f) {
			return f
		}
	}
	return nil
}

// judge reports each record whose value body reads and whose failure it does not ask for.
func (k *recordFailures) judge(body *ast.BlockStmt) {
	k.judgeCalls(body)
	k.judgePlaces(body)
}

// judgePlaces judges each place in body that holds a record another function, a list, a map or a
// result with several values gave it.
func (k *recordFailures) judgePlaces(body *ast.BlockStmt) {
	s := k.scan(body)
	seen := s.filledHere()
	withParents(body, func(n ast.Node, _ []ast.Node) {
		e, ok := n.(ast.Expr)
		if !ok {
			return
		}
		at, ok := s.placeOf(e)
		if !ok || seen[at] || !s.answers(e, at) {
			return
		}
		seen[at] = true
		if use := s.reads(at); use.value && !use.asked {
			failure := k.failureOf(k.pass.TypesInfo.TypeOf(e))
			k.pass.Reportf(e.Pos(), recordUnreadMsg, types.ExprString(e), failure.Name())
		}
	})
}

// answers is whether e, which names at, holds an answer: a record by value, or by pointer one of a
// type that is no object. A method's receiver is its caller's to ask.
func (s *recordScan) answers(e ast.Expr, at recordAt) bool {
	root, ok := at.root.(*types.Var)
	if !ok || root.IsField() || root.Kind() == types.RecvVar && at.path == "" {
		return false
	}
	t := s.pass.TypesInfo.TypeOf(e)
	if t == nil || s.failureOf(t) == nil {
		return false
	}
	if _, byPointer := t.Underlying().(*types.Pointer); !byPointer {
		return true
	}
	name := typeNameOf(t)
	return name != nil && !s.objects[name] && !s.pass.ImportObjectFact(name, new(notesFailuresFact))
}

// filledHere are the places the function puts a call's record in, or a copy of another place's:
// each is judged at the call, or with the place it is a copy of.
func (s *recordScan) filledHere() map[recordAt]bool {
	filled := map[recordAt]bool{}
	ast.Inspect(s.body, func(n ast.Node) bool {
		into, from := putsInto(n)
		if len(into) != len(from) {
			return true
		}
		for i, lhs := range into {
			if at, ok := s.placeOf(lhs); ok && s.judgedAtSource(from[i]) {
				filled[at] = true
			}
		}
		return true
	})
	return filled
}

// putsInto is what n, an assignment or a declaration, puts values in, and the values.
func putsInto(n ast.Node) (into, from []ast.Expr) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs, n.Rhs
	case *ast.ValueSpec:
		for _, name := range n.Names {
			into = append(into, name)
		}
		return into, n.Values
	}
	return nil, nil
}

// judgedAtSource is whether a record e gives is judged where e stands: a call, or another place.
func (s *recordScan) judgedAtSource(e ast.Expr) bool {
	e = ast.Unparen(e)
	if ref, ok := e.(*ast.UnaryExpr); ok && ref.Op == token.AND {
		e = ast.Unparen(ref.X)
	}
	if _, ok := e.(*ast.CallExpr); ok {
		return true
	}
	_, ok := s.placeOf(e)
	return ok
}

// judgeCalls judges each record a call in body gives.
func (k *recordFailures) judgeCalls(body *ast.BlockStmt) {
	withParents(body, func(n ast.Node, up []ast.Node) {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return
		}
		failure := k.failureOf(k.pass.TypesInfo.TypeOf(call))
		if failure == nil {
			return
		}
		if use := k.scan(body).use(call, up); use.value && !use.asked {
			k.pass.Reportf(call.Pos(), recordUnreadMsg, types.ExprString(call), failure.Name())
		}
	})
}

// withParents calls visit with each node of body and the nodes around it, the outermost first.
func withParents(body *ast.BlockStmt, visit func(n ast.Node, up []ast.Node)) {
	var up []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			up = up[:len(up)-1]
			return true
		}
		visit(n, up)
		up = append(up, n)
		return true
	})
}

// around is the nearest node around e that is more than e in brackets, its address or its target,
// with the part of that node e is, and the nodes around it.
func around(e ast.Expr, up []ast.Node) (ast.Expr, ast.Node, []ast.Node) {
	for i := len(up) - 1; i >= 0; i-- {
		switch n := up[i].(type) {
		case *ast.ParenExpr:
			e = n
		case *ast.StarExpr:
			e = n
		case *ast.UnaryExpr:
			if n.Op != token.AND {
				return e, n, up[:i]
			}
			e = n
		default:
			return e, n, up[:i]
		}
	}
	return e, nil, nil
}

// use is what the code around e, which stands for a whole record, does with it.
func (s *recordScan) use(e ast.Expr, up []ast.Node) recordUse {
	e, parent, up := around(e, up)
	switch n := parent.(type) {
	case *ast.SelectorExpr:
		return s.selected(n, up)
	case *ast.CallExpr:
		return s.handed(n, e, up)
	case *ast.AssignStmt:
		if i := slices.Index(n.Rhs, e); i >= 0 && len(n.Lhs) == len(n.Rhs) {
			return s.put(n.Lhs[i])
		}
	case *ast.ValueSpec:
		if i := slices.Index(n.Values, e); i >= 0 && len(n.Names) == len(n.Values) {
			return s.put(n.Names[i])
		}
	}
	return recordUse{asked: true}
}

// selected is what sel, a field or a method of the record, does with it.
func (s *recordScan) selected(sel *ast.SelectorExpr, up []ast.Node) recordUse {
	if storedInto(sel, up) {
		return recordUse{}
	}
	does := recordUse{asked: true}
	switch o := s.pass.TypesInfo.Uses[sel.Sel].(type) {
	case *types.Var:
		does.asked = s.holds(o) || isErrorType(o.Type())
		does.value = !does.asked
	case *types.Func:
		if decl := s.decls[o.Origin()]; decl != nil {
			does = s.does(o.Origin().Signature().Recv(), decl)
		} else {
			does = s.elsewhere(o.Origin(), receiverParam)
		}
	}
	if does.asked {
		return recordUse{asked: s.used(sel, up)}
	}
	return does
}

// storedInto is whether e is where an assignment or a range loop puts a value.
func storedInto(e ast.Expr, up []ast.Node) bool {
	e, parent, _ := around(e, up)
	switch n := parent.(type) {
	case *ast.AssignStmt:
		return slices.Contains(n.Lhs, e)
	case *ast.RangeStmt:
		return n.Key == e || n.Value == e
	}
	return false
}

// handed is what the function call calls does with the record it is given as arg.
func (s *recordScan) handed(call *ast.CallExpr, arg ast.Expr, up []ast.Node) recordUse {
	fn := calledOrigin(s.pass, call)
	i := slices.Index(call.Args, arg)
	if fn == nil || i < 0 {
		return recordUse{asked: true}
	}
	params := fn.Signature().Params()
	if fn.Signature().Variadic() && i >= params.Len()-1 {
		return recordUse{asked: true}
	}
	var does recordUse
	if decl := s.decls[fn]; decl != nil {
		does = s.does(params.At(i), decl)
	} else {
		does = s.elsewhere(fn, i)
	}
	if does.asked {
		return recordUse{asked: s.used(call, up)}
	}
	return does
}

// does is what decl, a function of the package, does with the record that comes in as p.
func (k *recordFailures) does(p *types.Var, decl *ast.FuncDecl) recordUse {
	if use, known := k.given[p]; known {
		return use
	}
	// A function that only calls itself asks nothing.
	k.given[p] = recordUse{}
	if decl.Body != nil {
		k.given[p] = k.scan(decl.Body).reads(recordAt{root: p})
	}
	return k.given[p]
}

// put is what is done with a record once it is put in lhs. One put in a field or a package's
// variable, and not read there in this function, is another function's to ask.
func (s *recordScan) put(lhs ast.Expr) recordUse {
	if isBlank(lhs) {
		return recordUse{}
	}
	at, ok := s.placeOf(lhs)
	if !ok {
		return recordUse{asked: true}
	}
	use := s.reads(at)
	if !use.value && (at.path != "" || at.root.Parent() == s.pass.Pkg.Scope()) {
		use.asked = true
	}
	return use
}

// isBlank is whether e is the blank name, which throws a value away.
func isBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "_"
}

// placeOf is the variable, or the field, the list's item or the map's reached from one, that e names.
// Two items are one place when they are written alike.
func (s *recordScan) placeOf(e ast.Expr) (recordAt, bool) {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		v, ok := s.pass.TypesInfo.ObjectOf(e).(*types.Var)
		return recordAt{root: v}, ok
	case *ast.StarExpr:
		return s.placeOf(e.X)
	case *ast.SelectorExpr:
		if v, ok := s.pass.TypesInfo.Uses[e.Sel].(*types.Var); !ok || !v.IsField() {
			return recordAt{}, false
		}
		at, ok := s.placeOf(e.X)
		at.path += "." + e.Sel.Name
		return at, ok
	case *ast.IndexExpr:
		at, ok := s.placeOf(e.X)
		at.path += "[" + types.ExprString(e.Index) + "]"
		return at, ok
	}
	return recordAt{}, false
}

// reads is what the function does with the record kept at the place at.
func (s *recordScan) reads(at recordAt) recordUse {
	if s.records[at] {
		return recordUse{}
	}
	s.records[at] = true
	defer delete(s.records, at)
	var use recordUse
	withParents(s.body, func(n ast.Node, up []ast.Node) {
		if e, ok := s.standsFor(n, at); ok && !storedInto(e, up) && !declares(e, up) {
			use = use.and(s.use(e, up))
		}
	})
	return use
}

// standsFor is n as an expression, and whether it names the place at.
func (s *recordScan) standsFor(n ast.Node, at recordAt) (ast.Expr, bool) {
	switch e := n.(type) {
	case *ast.Ident:
		is, ok := s.placeOf(e)
		return e, ok && is == at
	case *ast.SelectorExpr:
		is, ok := s.placeOf(e)
		return e, ok && is == at
	case *ast.IndexExpr:
		is, ok := s.placeOf(e)
		return e, ok && is == at
	}
	return nil, false
}

// declares is whether e is a name a var declaration declares.
func declares(e ast.Expr, up []ast.Node) bool {
	id, ok := e.(*ast.Ident)
	if !ok || len(up) == 0 {
		return false
	}
	spec, ok := up[len(up)-1].(*ast.ValueSpec)
	return ok && slices.Contains(spec.Names, id)
}

// used is whether the value of e does something: anything but being thrown away.
func (s *recordScan) used(e ast.Expr, up []ast.Node) bool {
	for i := len(up) - 1; i >= 0; i-- {
		switch n := up[i].(type) {
		case *ast.CallExpr:
			if slices.Contains(n.Args, e) && !s.pass.TypesInfo.Types[n.Fun].IsType() {
				return true
			}
			e = n
		case *ast.AssignStmt:
			return slices.ContainsFunc(takers(n.Lhs, slices.Index(n.Rhs, e)), s.answerUsed)
		case *ast.ValueSpec:
			names := make([]ast.Expr, len(n.Names))
			for j, name := range n.Names {
				names[j] = name
			}
			return slices.ContainsFunc(takers(names, slices.Index(n.Values, e)), s.answerUsed)
		case *ast.ExprStmt:
			return s.pass.TypesInfo.Types[e].IsVoid()
		case *ast.CompositeLit:
			return true
		case ast.Expr:
			e = n
		default:
			return true
		}
	}
	return true
}

// takers is what takes the value at i: its own variable, or every one of a call's several.
func takers(lhs []ast.Expr, i int) []ast.Expr {
	if i <= 0 {
		return lhs
	}
	return lhs[i : i+1]
}

// answerUsed is whether an answer put in lhs is used: kept in a field, or used from its variable.
func (s *recordScan) answerUsed(lhs ast.Expr) bool {
	if isBlank(lhs) {
		return false
	}
	id, ok := ast.Unparen(lhs).(*ast.Ident)
	if !ok {
		return true
	}
	o := s.pass.TypesInfo.ObjectOf(id)
	if s.asked[o] {
		return false
	}
	s.asked[o] = true
	defer delete(s.asked, o)
	found := false
	withParents(s.body, func(n ast.Node, up []ast.Node) {
		use, isID := n.(*ast.Ident)
		if !found && isID && s.pass.TypesInfo.Uses[use] == o && !storedInto(use, up) {
			found = s.used(use, up)
		}
	})
	return found
}
