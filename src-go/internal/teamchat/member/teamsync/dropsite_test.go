package teamsync

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// The class this guards (issue #422): an event the link judges out counted as dropped with no
// reason anyone can read. Every drop goes through judged.drop, which counts it under its reason
// (status's `dropped_by`) and logs it; a bare `Counts.Dropped++` anywhere else in the package
// is a drop whose reason is lost.
func TestEveryDropIsCountedWithItsReason(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "drop" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if bareDrop(n) {
					t.Errorf("%s: %s counts a drop without its reason; call judged.drop", fset.Position(n.Pos()), fn.Name.Name)
				}
				return true
			})
		}
	}
	if checked == 0 {
		t.Fatal("no source file was checked")
	}
}

// bareDrop is `<x>.Dropped++` or `<x>.Dropped += <n>`.
func bareDrop(n ast.Node) bool {
	var lhs ast.Expr
	switch s := n.(type) {
	case *ast.IncDecStmt:
		lhs = s.X
	case *ast.AssignStmt:
		if s.Tok != token.ADD_ASSIGN || len(s.Lhs) != 1 {
			return false
		}
		lhs = s.Lhs[0]
	default:
		return false
	}
	sel, ok := lhs.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Dropped"
}

// Plan 00267's success criterion, the sweep of every drop and ignore call site: an event the
// link judges out is bounced or is no loss. take is the one place a verdict's drop or ignore is
// applied, and it asks proto.Judge.Bounce first, which owes the bounce for every row of DESIGN A
// marked "bounce"; so judged.drop and sess.ignored are called only from take, apart from a drop
// with no event id (DESIGN A row 4, an event that does not parse: no id, no sender, nothing to
// bounce to). A new drop or ignore site would bypass the bounce.
func TestEveryDropAndIgnoreSiteAsksForItsBounce(t *testing.T) {
	sites := 0
	for name, f := range parsedSources(t) {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			sites += checkDropSites(t, name, fn)
		}
	}
	if sites < 3 {
		t.Fatalf("%d drop and ignore sites found; the sweep reads nothing", sites)
	}
}

// checkDropSites reports each drop with an id and each ignore in fn when fn does not ask
// proto.Judge.Bounce, and is how many drop and ignore sites fn holds.
func checkDropSites(t *testing.T, file string, fn *ast.FuncDecl) int {
	t.Helper()
	asksBounce := callsMethod(fn.Body, "Bounce")
	sites := 0
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		switch method(call) {
		case "drop":
			sites++
			if !asksBounce && !noID(call) {
				t.Errorf("%s: %s drops an event with an id without asking proto.Judge.Bounce; apply verdicts through take", file, fn.Name.Name)
			}
		case "ignored":
			sites++
			if !asksBounce {
				t.Errorf("%s: %s ignores an event without asking proto.Judge.Bounce; apply verdicts through take", file, fn.Name.Name)
			}
		}
		return true
	})
	return sites
}

// parsedSources are the package's non-test files, parsed.
func parsedSources(t *testing.T) map[string]*ast.File {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*ast.File{}
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = f
	}
	return out
}

// method is the name a call calls as a method or selector, "" for a plain call.
func method(call *ast.CallExpr) string {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return ""
}

// callsMethod is whether body calls a method named name.
func callsMethod(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && method(call) == name {
			found = true
		}
		return !found
	})
	return found
}

// noID is whether a drop call's first argument is the empty string literal.
func noID(call *ast.CallExpr) bool {
	if len(call.Args) == 0 {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	return ok && lit.Value == `""`
}
