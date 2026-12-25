package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// RecordFailureUnread flags a record whose value is read and whose failure is not.
var RecordFailureUnread = &analysis.Analyzer{
	Name: "project_record_failure_unread",
	Doc: `project_record_failure_unread flags, outside test files, a record a call gave whose value a
function reads without asking the field that holds its failure.

A record holds a failure when one of its fields is an error, or when the package puts an error in
one (as itself or in a text). The function has asked when it reads that field, calls a method that
reads it, or hands the whole record on. A type that is an error itself is not judged.

Not caught: a record taken from a list, a map, a channel or a result with several values; a text
field of another package's type; a method of another package's type, taken to ask; a failure asked
for and then ignored.

How to fix: ask the failure before the value, or read the value through a method that gives it
only when there is no failure.`,
	Run:        perPass(runRecordFailureUnread),
	ResultType: noResultType,
}

const recordUnreadMsg = "%s is read and its failure (%s) is not asked for in this function (project_record_failure_unread): a value beside a failure is no answer"

// recordFailures is the package judged: which fields hold a failure, and which methods read one.
type recordFailures struct {
	pass *analysis.Pass
	// fields are the fields of this package's types an error is put in.
	fields map[types.Object]bool
	decls  map[*types.Func]*ast.FuncDecl
}

func runRecordFailureUnread(pass *analysis.Pass) {
	k := &recordFailures{pass: pass, fields: map[types.Object]bool{}, decls: declsByFunc(pass)}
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
	case *ast.KeyValueExpr:
		if id, ok := n.Key.(*ast.Ident); ok && k.holdsError(n.Value) {
			if v, isVar := k.pass.TypesInfo.Uses[id].(*types.Var); isVar && v.IsField() {
				k.fields[v] = true
			}
		}
	}
	return true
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
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok || s.NumFields() < 2 {
		return nil
	}
	for f := range s.Fields() {
		if isErrorType(f.Type()) || k.fields[f] {
			return f
		}
	}
	return nil
}

// judge reports each record a call in body gives whose value is read there and its failure is not.
func (k *recordFailures) judge(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
				k.given(body, n.Lhs[0], n.Rhs[0])
			}
		case *ast.ValueSpec:
			if len(n.Names) == 1 && len(n.Values) == 1 {
				k.given(body, n.Names[0], n.Values[0])
			}
		case *ast.SelectorExpr:
			k.direct(n)
		}
		return true
	})
}

// given judges the record a call's result was put in.
func (k *recordFailures) given(body *ast.BlockStmt, rec, from ast.Expr) {
	call, ok := ast.Unparen(from).(*ast.CallExpr)
	if !ok {
		return
	}
	failure := k.failureOf(k.pass.TypesInfo.TypeOf(call))
	if failure == nil {
		return
	}
	if value, asked := k.reads(body, types.ExprString(rec)); value && !asked {
		k.pass.Reportf(call.Pos(), recordUnreadMsg, types.ExprString(rec), failure.Name())
	}
}

// direct judges a value read straight off a call's result, whose failure nothing can ask any more.
func (k *recordFailures) direct(sel *ast.SelectorExpr) {
	call, ok := ast.Unparen(sel.X).(*ast.CallExpr)
	if !ok {
		return
	}
	failure := k.failureOf(k.pass.TypesInfo.TypeOf(call))
	if failure != nil && !k.asks(sel, map[types.Object]bool{}) {
		k.pass.Reportf(call.Pos(), recordUnreadMsg, types.ExprString(call), failure.Name())
	}
}

// asks is whether sel reads a failure: the field that holds one, or a method that reads it.
func (k *recordFailures) asks(sel *ast.SelectorExpr, seen map[types.Object]bool) bool {
	o := k.pass.TypesInfo.Uses[sel.Sel]
	switch o := o.(type) {
	case *types.Var:
		return k.fields[o] || isErrorType(o.Type())
	case *types.Func:
		decl := k.decls[o]
		if decl == nil {
			return true
		}
		if seen[o] {
			return false
		}
		seen[o] = true
		return someNode(decl.Body, func(n ast.Node) bool {
			inner, ok := n.(*ast.SelectorExpr)
			return ok && k.failureOf(k.pass.TypesInfo.TypeOf(inner.X)) != nil && k.asks(inner, seen)
		})
	}
	return false
}

// reads is whether body reads a value of the record named rec, and whether it asks for its failure
// or hands the whole record on.
func (k *recordFailures) reads(body *ast.BlockStmt, rec string) (value, asked bool) {
	seen := stored(body)
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || types.ExprString(sel.X) != rec {
			e, isExpr := n.(ast.Expr)
			asked = asked || isExpr && !seen[e] && types.ExprString(e) == rec
			return true
		}
		seen[sel.X] = true
		if !seen[sel] {
			asks := k.asks(sel, map[types.Object]bool{})
			asked, value = asked || asks, value || !asks
		}
		return true
	})
	return value, asked
}

// stored is every expression of body that a value is put in, not read from.
func stored(body *ast.BlockStmt) map[ast.Expr]bool {
	into := map[ast.Expr]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
				for _, lhs := range n.Lhs {
					into[lhs] = true
				}
			}
		case *ast.ValueSpec:
			for _, name := range n.Names {
				into[name] = true
			}
		}
		return true
	})
	return into
}
