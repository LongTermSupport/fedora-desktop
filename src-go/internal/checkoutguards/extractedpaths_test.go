package checkoutguards

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// srcGoModule is this module's path, as a literal naming one of its packages spells it.
const srcGoModule = "github.com/LongTermSupport/fedora-desktop/src-go"

// Defence Before Fix, "a literal that names an extracted tree" (Plan 00270 Task 2.6): once a tree
// of src-go/extracted-trees.tsv is deleted here, a string naming it by its old path ("internal/
// execx", module+"/internal/reexec") matches nothing, so a test keyed on it passes and proves
// nothing: two import guards and a sweep exclusion did so when the kit left. No Go literal of
// this module may name an extracted tree by its old path; name the package where it lives now.
// The nested qa module is not swept: its rule fixtures and gate tests build worlds of their own.
// A tree that is frozen but still tracked here (listed, not yet deleted) is not judged: its old
// path still names a package that builds, so a literal naming it is not yet a dead one.
func TestNoLiteralNamesAnExtractedTree(t *testing.T) {
	tracked := trackedFiles(t, repoRoot)
	trees := deletedTrees(extractedTrees(t), tracked)
	if len(trees) == 0 {
		t.Fatal("src-go/extracted-trees.tsv lists no src-go tree deleted here: the sweep would prove nothing")
	}
	judged := 0
	for _, path := range tracked {
		rel, ok := strings.CutPrefix(path, "src-go/")
		if !ok || !strings.HasSuffix(rel, ".go") || strings.HasPrefix(rel, "vendor/") || strings.HasPrefix(rel, "qa/") || slices.Contains(strings.Split(rel, "/"), "testdata") {
			continue
		}
		judged++
		for _, hit := range literalsNamingTrees(t, filepath.Join(repoRoot, path), trees) {
			t.Errorf("%s: %q names an extracted tree by its old path; name the package where it lives now (src-go/extracted-trees.tsv)", hit.pos, hit.text)
		}
	}
	if judged == 0 {
		t.Fatal("the sweep judged no Go file: it proved nothing")
	}
}

// The check can fail, and only on this module's spelling: a bare path, a path under one, the
// module's own import path and a "/"-led suffix are found; another module's path, a path that
// only shares a prefix, and a tree that was not extracted are not.
func TestTheExtractedTreeCheckDiscriminates(t *testing.T) {
	trees := []string{"internal/alpha", "internal/beta"}
	src := `package x

var (
	a = "internal/alpha"
	b = "internal/beta/frame"
	c = "` + srcGoModule + `/internal/alpha"
	d = "/internal/beta"
	e = "example.com/app/internal/alpha"
	f = "internal/betax"
	g = "internal/teams"
	h = "github.com/example/kit/alpha"
)
`
	file := filepath.Join(t.TempDir(), "x.go")
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, hit := range literalsNamingTrees(t, file, trees) {
		got = append(got, hit.text)
	}
	want := []string{"internal/alpha", "internal/beta/frame", srcGoModule + "/internal/alpha", "/internal/beta"}
	if !slices.Equal(got, want) {
		t.Errorf("found %q, want %q", got, want)
	}
}

// The deleted trees are those no tracked file is under: a frozen tree still here is kept out, and
// a tree that only shares a prefix with a tracked path is not mistaken for it.
func TestDeletedTreesKeepsOnlyTreesNoFileIsUnder(t *testing.T) {
	trees := []string{"internal/alpha", "internal/beta", "internal/gamma"}
	tracked := []string{"src-go/internal/beta/frame/frame.go", "src-go/internal/alphax/x.go", "internal/gamma/g.go"}
	if got, want := deletedTrees(trees, tracked), []string{"internal/alpha", "internal/gamma"}; !slices.Equal(got, want) {
		t.Errorf("deletedTrees = %q, want %q", got, want)
	}
}

// deletedTrees is each of trees (paths from src-go) that no tracked file (a path from the
// repository root) is under.
func deletedTrees(trees, tracked []string) []string {
	var deleted []string
	for _, tree := range trees {
		here := slices.ContainsFunc(tracked, func(path string) bool {
			return strings.HasPrefix(path, "src-go/"+tree+"/")
		})
		if !here {
			deleted = append(deleted, tree)
		}
	}
	return deleted
}

// extractedTrees is every src-go tree of src-go/extracted-trees.tsv, as a path from src-go.
func extractedTrees(t *testing.T) []string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(repoRoot, "src-go", "extracted-trees.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var trees []string
	for line := range strings.SplitSeq(string(text), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		tree, _, found := strings.Cut(line, "\t")
		if !found {
			t.Fatalf("extracted-trees.tsv: no tab in %q", line)
		}
		if rel, ok := strings.CutPrefix(strings.TrimSuffix(tree, "/"), "src-go/"); ok {
			trees = append(trees, rel)
		}
	}
	return trees
}

type literalHit struct {
	pos  token.Position
	text string
}

// literalsNamingTrees is each string literal of the Go file that names one of trees (paths from
// src-go) by this module's spelling: the tree or a path under it, bare, "/"-led, or after the
// module's import path.
func literalsNamingTrees(t *testing.T, file string, trees []string) []literalHit {
	t.Helper()
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var hits []literalHit
	ast.Inspect(parsed, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		text, uerr := strconv.Unquote(lit.Value)
		if uerr != nil {
			t.Fatalf("%s: %v", fset.Position(lit.Pos()), uerr)
		}
		if namesTree(text, trees) {
			hits = append(hits, literalHit{pos: fset.Position(lit.Pos()), text: text})
		}
		return true
	})
	return hits
}

func namesTree(text string, trees []string) bool {
	rest := strings.TrimPrefix(strings.TrimPrefix(text, srcGoModule), "/")
	for _, tree := range trees {
		if rest == tree || strings.HasPrefix(rest, tree+"/") {
			return true
		}
	}
	return false
}
