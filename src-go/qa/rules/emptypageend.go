package rules

import (
	"go/ast"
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
condition with a use of the same page's End, and an if whose condition is only that test and
whose body is a lone break. A page is a struct (or a pointer to one) with a Chunk field (a slice,
or a pointer to one) and an End field.

The Matrix client-server API says a read has no more events only when the page carries no end
token; a page with no events and an end token is a page whose events the server dropped (a type
filter applied after the page was taken, events the caller may not see) with more beyond it. A
reader that stops on the empty page reads a room's history short and says nothing: a receipt,
an anchor or a notice older than the empty page is never seen (Plan 00265 R81 review, the
history window's read; then the reports room's receipts, the sync gap's fill, the questions
room's backward build, the engine's recovery read, the lifecycle notice scan, the traffic probe,
the restore's room read and the v1 migration's history).

Not flagged: a test of the chunk that only keeps or uses the page (an if with more than a
break); a forward read's empty page taken as the head with more than a break; a condition on
the end token alone; a struct that is no page.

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
		inner := map[ast.Node]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			for _, at := range emptyPageEnds(pass, n, inner) {
				pass.Reportf(at, msgEmptyPageEnd)
			}
			return true
		})
	}
}

// emptyPageEnds are where n ends a read on an empty page: each empty-chunk test of an && or ||
// chain that also reads the page's End, or an if that breaks on an empty chunk alone.
func emptyPageEnds(pass *analysis.Pass, n ast.Node, inner map[ast.Node]bool) []token.Pos {
	var out []token.Pos
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if inner[n] || (n.Op != token.LOR && n.Op != token.LAND) {
			return nil
		}
		terms := logicalTerms(n, inner)
		for _, t := range terms {
			if base, ok := emptyChunkTest(pass, t); ok && usesEnd(pass, terms, base) {
				out = append(out, t.Pos())
			}
		}
	case *ast.IfStmt:
		if _, ok := emptyChunkTest(pass, n.Cond); ok && loneBreak(n) {
			out = append(out, n.Cond.Pos())
		}
	}
	return out
}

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

// loneBreak is whether s's body is one break, with no else.
func loneBreak(s *ast.IfStmt) bool {
	if s.Else != nil || len(s.Body.List) != 1 {
		return false
	}
	br, ok := s.Body.List[0].(*ast.BranchStmt)
	return ok && br.Tok == token.BREAK && br.Label == nil
}
