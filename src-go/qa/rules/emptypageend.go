package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// The fields of a Matrix /messages page: its events and the token to read on from.
const (
	pageChunkField = "Chunk"
	pageEndField   = "End"
)

// EmptyPageEnd forbids ending a /messages read on a page that holds no events.
var EmptyPageEnd = &analysis.Analyzer{
	Name: "project_empty_page_end",
	Doc: `project_empty_page_end flags, in non-test files, a /messages read whose end is decided by an
empty page: a test of a page's Chunk against empty (len compared with 0) made in one && or ||
condition with a use of the same page's End; and, in a function that does not name Forward, a
test that a chunk is empty (len == 0, < 1 or <= 0) that is an if's condition or one of its ||
terms, where the if's body ends in a break or a return. A page is a struct (or a pointer to one)
with a Chunk field (a slice, or a pointer to one) and an End field.

The Matrix client-server API says a read has no more events only when the page carries no end
token; a page with no events and an end token is a page whose events the server dropped (a type
filter applied after the page was taken, events the caller may not see) with more beyond it. A
reader that stops on the empty page reads a room's history short and says nothing: a receipt,
an anchor or a notice older than the empty page is never seen (Plan 00265 R81 review, the
history window's read; then the reports room's receipts, the sync gap's fill, the questions
room's backward build, the engine's recovery read, the lifecycle notice scan, the traffic probe,
the restore's room read and the v1 migration's history).

Not flagged: a test that the chunk holds events (it keeps or uses the page); an if whose body
does not end in a break or a return; a forward read's empty page, its head (the function names
Forward); a condition on the end token alone; a struct that is no page.

How to fix: end the read only on a missing end token (and on the read's own stop, a page bound
or an event older than it wants); read on past an empty page from its end token. A read with no
page bound refuses a page whose end token is the token it was read from, so a server that does
not move cannot hold it for ever.`,
	Run:        perPass(runEmptyPageEnd),
	ResultType: noResultType,
}

const msgEmptyPageEnd = "an empty page decides where a /messages read ends (project_empty_page_end): end the read only on a missing end token, and read on past an empty page"

func runEmptyPageEnd(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		reported := map[token.Pos]bool{}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			forward := readsForward(fn.Body)
			inner := map[ast.Node]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				for _, at := range emptyPageEnds(pass, n, inner, forward) {
					if !reported[at] {
						reported[at] = true
						pass.Reportf(at, msgEmptyPageEnd)
					}
				}
				return true
			})
		}
	}
}

// emptyPageEnds are where n ends a read on an empty page: each empty-chunk test of an && or ||
// chain that also reads the page's End, and, in a function that does not read forwards, each
// test for an empty chunk that is an if's condition or one of its || terms, where the if's body
// ends in a break or a return.
func emptyPageEnds(pass *analysis.Pass, n ast.Node, inner map[ast.Node]bool, forward bool) []token.Pos {
	var out []token.Pos
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if inner[n] || (n.Op != token.LOR && n.Op != token.LAND) {
			return nil
		}
		terms := logicalTerms(n, map[ast.Node]bool{})
		markInner(n, inner)
		for _, t := range terms {
			if base, ok := emptyChunkTest(pass, t); ok && usesEnd(pass, terms, base) {
				out = append(out, t.Pos())
			}
		}
	case *ast.IfStmt:
		if forward || !endsRead(n.Body) {
			return nil
		}
		for _, t := range orTerms(n.Cond) {
			if isEmptyTest(pass, t) {
				out = append(out, t.Pos())
			}
		}
	}
	return out
}

// markInner marks every && and || chain under e, so each chain is judged once, whole.
func markInner(e ast.Expr, inner map[ast.Node]bool) {
	logicalTerms(e, inner)
}

// orTerms are the operands of e's || chain (through parentheses), e itself when it is none.
func orTerms(e ast.Expr) []ast.Expr {
	e = ast.Unparen(e)
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.LOR {
		return append(orTerms(b.X), orTerms(b.Y)...)
	}
	return []ast.Expr{e}
}

// isEmptyTest is whether e says a page's chunk is empty: len == 0, len < 1 or len <= 0.
func isEmptyTest(pass *analysis.Pass, e ast.Expr) bool {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if _, isPage := chunkLen(pass, b.X); isPage {
		n, ok := intConst(pass, b.Y)
		return ok && (b.Op == token.EQL && n == 0 || b.Op == token.LSS && n == 1 || b.Op == token.LEQ && n == 0)
	}
	if _, isPage := chunkLen(pass, b.Y); isPage {
		n, ok := intConst(pass, b.X)
		return ok && (b.Op == token.EQL && n == 0 || b.Op == token.GTR && n == 1 || b.Op == token.GEQ && n == 0)
	}
	return false
}

// intConst is e's value when it is an integer constant.
func intConst(pass *analysis.Pass, e ast.Expr) (int64, bool) {
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	return constant.Int64Val(tv.Value)
}

// endsRead is whether b's last statement is a return or a break.
func endsRead(b *ast.BlockStmt) bool {
	if len(b.List) == 0 {
		return false
	}
	switch s := b.List[len(b.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.BREAK
	}
	return false
}

// readsForward is whether body names Forward (matrix.Forward): a forward read's empty page is
// its head, not a page to read past.
func readsForward(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			found = found || x.Name == forwardName
		case *ast.SelectorExpr:
			found = found || x.Sel.Name == forwardName
		}
		return !found
	})
	return found
}

const forwardName = "Forward"

// logicalTerms are the operands of e's && and || chain (through parentheses); every inner
// chain is marked so it is not judged again on its own.
func logicalTerms(e ast.Expr, inner map[ast.Node]bool) []ast.Expr {
	if p, ok := e.(*ast.ParenExpr); ok {
		return logicalTerms(p.X, inner)
	}
	b, ok := e.(*ast.BinaryExpr)
	if !ok || (b.Op != token.LOR && b.Op != token.LAND) {
		return []ast.Expr{e}
	}
	inner[b] = true
	return append(logicalTerms(b.X, inner), logicalTerms(b.Y, inner)...)
}

// emptyChunkTest is the page whose Chunk e compares with 0 through len, as its source text.
func emptyChunkTest(pass *analysis.Pass, e ast.Expr) (string, bool) {
	b, ok := ast.Unparen(e).(*ast.BinaryExpr)
	if !ok || !comparison(b.Op) {
		return "", false
	}
	switch {
	case isZero(pass, b.Y):
		return chunkLen(pass, b.X)
	case isZero(pass, b.X):
		return chunkLen(pass, b.Y)
	}
	return "", false
}

func comparison(op token.Token) bool {
	return op == token.EQL || op == token.NEQ || op == token.GTR || op == token.LSS || op == token.GEQ || op == token.LEQ
}

// chunkLen is the page of len(page.Chunk) or len(*page.Chunk), as its source text.
func chunkLen(pass *analysis.Pass, e ast.Expr) (string, bool) {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return "", false
	}
	if fn, isIdent := call.Fun.(*ast.Ident); !isIdent || fn.Name != "len" {
		return "", false
	}
	arg := ast.Unparen(call.Args[0])
	if star, isStar := arg.(*ast.StarExpr); isStar {
		arg = ast.Unparen(star.X)
	}
	sel, ok := arg.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != pageChunkField || !isPage(pass.TypesInfo.TypeOf(sel.X)) {
		return "", false
	}
	return types.ExprString(sel.X), true
}

// isPage is whether t (or what it points to) is a struct with a slice Chunk and an End.
func isPage(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	s, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	chunk, end := false, false
	for f := range s.Fields() {
		switch f.Name() {
		case pageChunkField:
			ft := f.Type().Underlying()
			if p, isPtr := ft.(*types.Pointer); isPtr {
				ft = p.Elem().Underlying()
			}
			_, chunk = ft.(*types.Slice)
		case pageEndField:
			end = true
		}
	}
	return chunk && end
}

// usesEnd is whether any of terms reads base's End.
func usesEnd(pass *analysis.Pass, terms []ast.Expr, base string) bool {
	found := false
	for _, t := range terms {
		ast.Inspect(t, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == pageEndField &&
				isPage(pass.TypesInfo.TypeOf(sel.X)) && types.ExprString(sel.X) == base {
				found = true
			}
			return !found
		})
	}
	return found
}
