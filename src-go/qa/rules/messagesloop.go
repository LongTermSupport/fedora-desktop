package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// The package whose one loop reads /messages pages, and the page type its Messages returns.
const (
	matrixPackage    = "matrix"
	messagesPageType = "MessagesPage"
)

// MessagesLoop forbids a /messages read in a loop of its own outside matrix.ReadPages.
var MessagesLoop = &analysis.Analyzer{
	Name: "project_messages_loop",
	Doc: `project_messages_loop flags, in non-test files outside the matrix package, a call of a
method named Messages that returns the matrix package's MessagesPage when the call lies in a for
or range statement's body (or its condition or post statement) within the same function, not
inside a function literal.

Class: a paging read that ends at its cap without saying so. Teamchat's /messages readers each
wrote their own backward loop, and each chose what reaching its page cap meant: a refusal, a
refusal turned into a logged skip, a flagged partial result, or a quiet partial result. The
engine's send recovery read at most five pages and then returned what it had read as if whole,
so a tried send older than the window was posted again as a duplicate (Plan 00267 Task 8.1; the
review of every page cap). matrix.ReadPages is the one loop: it reads past an empty page, ends
only on a missing end token (or a forward head, or the caller's stop), refuses a page that does
not move, and at its cap returns a *matrix.PageCapError, so a reader that goes on past its cap
must say so with an errors.As of its own.

Not flagged: matrix.ReadPages itself (package matrix); a visit closure handed to it; one page
read outside a loop (a verb's newest page); a page read in a closure that a loop calls (one page
per room); a call in a for statement's init, which runs once; a Messages method that returns no
MessagesPage; test files. Known limits: a page loop made by recursion or a goto, a page read in
a named helper a loop calls, a closure written outside the loop that a loop calls, and a
Messages method value called in a loop, are not followed.

How to fix: read through matrix.ReadPages with the reader's own cap constant and visit, and map
a *matrix.PageCapError to the reader's own surface (an exits refusal, an outcome, a gap); a
reader that resumes (a forward position kept between ticks) takes the error's Next and says in a
comment why the cap is not a loss.`,
	Run:        perPass(runMessagesLoop),
	ResultType: noResultType,
}

const msgMessagesLoop = "a /messages read loops outside matrix.ReadPages (project_messages_loop): read pages through matrix.ReadPages, whose cap is a *matrix.PageCapError, never a quiet end"

func runMessagesLoop(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), matrixPackage) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			flagLoopedPages(pass, fn.Body, 0)
		}
	}
}

// flagLoopedPages reports each page read under n at loop depth depth or deeper; a function
// literal starts again at depth 0, as it runs when it is called, not where it is written.
func flagLoopedPages(pass *analysis.Pass, n ast.Node, depth int) {
	ast.Inspect(n, func(c ast.Node) bool {
		switch x := c.(type) {
		case *ast.FuncLit:
			if x != n {
				flagLoopedPages(pass, x.Body, 0)
				return false
			}
		case *ast.ForStmt:
			flagForStmt(pass, x, depth)
			return false
		case *ast.RangeStmt:
			if x != n {
				flagLoopedPages(pass, x.Body, depth+1)
				return false
			}
		case *ast.CallExpr:
			if depth > 0 && readsPage(pass, x) {
				pass.Reportf(x.Pos(), msgMessagesLoop)
			}
		}
		return true
	})
}

// flagForStmt judges a for statement: its init runs once, at depth; its condition, post
// statement and body run each time round, one loop deeper.
func flagForStmt(pass *analysis.Pass, x *ast.ForStmt, depth int) {
	if x.Init != nil {
		flagLoopedPages(pass, x.Init, depth)
	}
	for _, part := range []ast.Node{x.Cond, x.Post, x.Body} {
		if part != nil {
			flagLoopedPages(pass, part, depth+1)
		}
	}
}

// readsPage is whether call is a Messages method whose first result is the matrix package's
// MessagesPage.
func readsPage(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Messages" {
		return false
	}
	sig, ok := pass.TypesInfo.TypeOf(sel).(*types.Signature)
	if !ok || sig.Results().Len() == 0 {
		return false
	}
	named, ok := sig.Results().At(0).Type().(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Name() == messagesPageType && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), matrixPackage)
}
