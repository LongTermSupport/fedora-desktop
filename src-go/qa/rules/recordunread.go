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
	Doc: `project_record_failure_unread flags, outside test files, a record a call gave whose value a
function reads without asking the field that holds its failure.

A record holds a failure when one of its fields is an error, or when the package puts an error in
one (as itself or in a text). The function has asked when it reads that field, or calls a method
that does, and uses the answer; a function of the package it hands the record to is judged the same
way. Handing the whole record to anything else counts as asking. A copy is followed. A type that is
an error itself is not judged.

The ask may stand anywhere in the function: the order is not judged.

Not caught: a record taken from a list, a map, a channel or a result with several values; a text
field of another package's type, or one filled from a variable that holds the error's text; a method
of another package's type, taken to ask; a failure used without telling the person or the caller.

How to fix: ask for the failure and use the answer, or read the value through a method that gives it
only when there is no failure.`,
	Run:        perPass(runRecordFailureUnread),
	ResultType: noResultType,
}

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
	decls  map[*types.Func]*ast.FuncDecl
	// given is what a function of the package does with a record, by the parameter it comes in.
	given map[types.Object]recordUse
}

// recordScan follows records through one function's body.
type recordScan struct {
	*recordFailures
	body *ast.BlockStmt
	// records and answers are being followed, so a copy of a copy ends.
	records map[recordAt]bool
	answers map[types.Object]bool
}

func runRecordFailureUnread(pass *analysis.Pass) {
	k := &recordFailures{pass: pass, fields: map[types.Object]bool{}, decls: declsByFunc(pass), given: map[types.Object]recordUse{}}
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			ast.Inspect(f, k.learn)
		}
	}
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

func (k *recordFailures) scan(body *ast.BlockStmt) *recordScan {
	return &recordScan{recordFailures: k, body: body, records: map[recordAt]bool{}, answers: map[types.Object]bool{}}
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
		if isErrorType(f.Type()) || k.fields[f] {
			return f
		}
	}
	return nil
}

// judge reports each record a call in body gives whose value is read and its failure is not.
func (k *recordFailures) judge(body *ast.BlockStmt) {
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
		does.asked = s.fields[o] || isErrorType(o.Type())
		does.value = !does.asked
	case *types.Func:
		if decl := s.decls[o.Origin()]; decl != nil {
			does = s.does(o.Origin().Signature().Recv(), decl)
		}
	}
	if does.asked {
		return recordUse{asked: s.used(sel, up)}
	}
	return does
}

// storedInto is whether e is where an assignment puts a value.
func storedInto(e ast.Expr, up []ast.Node) bool {
	e, parent, _ := around(e, up)
	as, ok := parent.(*ast.AssignStmt)
	return ok && slices.Contains(as.Lhs, e)
}

// handed is what the function call calls does with the record it is given as arg.
func (s *recordScan) handed(call *ast.CallExpr, arg ast.Expr, up []ast.Node) recordUse {
	fn := calledOrigin(s.pass, call)
	i := slices.Index(call.Args, arg)
	decl := s.decls[fn]
	if fn == nil || i < 0 || decl == nil {
		return recordUse{asked: true}
	}
	params := fn.Signature().Params()
	if fn.Signature().Variadic() && i >= params.Len()-1 {
		return recordUse{asked: true}
	}
	does := s.does(params.At(i), decl)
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

// placeOf is the variable, or the field reached from one, that e names.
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
	if s.answers[o] {
		return false
	}
	s.answers[o] = true
	defer delete(s.answers, o)
	found := false
	withParents(s.body, func(n ast.Node, up []ast.Node) {
		use, isID := n.(*ast.Ident)
		if !found && isID && s.pass.TypesInfo.Uses[use] == o && !storedInto(use, up) {
			found = s.used(use, up)
		}
	})
	return found
}
