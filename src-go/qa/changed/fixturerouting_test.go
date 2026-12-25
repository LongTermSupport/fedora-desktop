package changed

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goReader is a repository path outside src-go/ and the src-go package (relative to src-go) whose
// Go source names it.
type goReader struct {
	path, pkg string
}

// fixtureTree is the tree of fixtures, which exist only to be read by tests. A path elsewhere that
// a Go test names is as often a sample, a prefix or a fake tree's entry as a read, and the name
// scan cannot tell them apart (197 such names, almost none reads, when this was written), so the
// rule is drawn here (#670).
const fixtureTree = "tests/fixtures/"

// goFixtureReaders is each fixture path a package names (goPathMentions) that exists in the tree,
// less the mentions that read no real file (goMentionsOnlyPackages, goMentionsOnly).
func goFixtureReaders(t *testing.T, root string) []goReader {
	t.Helper()
	var out []goReader
	for pkg, paths := range goPathMentions(t, filepath.Join(root, "src-go")) {
		if _, ok := goMentionsOnlyPackages[pkg]; ok {
			continue
		}
		for _, p := range paths {
			if _, mentionOnly := goMentionsOnly[[2]string{pkg, p}]; mentionOnly || !strings.HasPrefix(p, fixtureTree) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, p)); err != nil {
				continue
			}
			r := goReader{path: p, pkg: pkg}
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b goReader) int { return strings.Compare(a.path+" "+a.pkg, b.path+" "+b.pkg) })
	return out
}

// fixturesWithNoReader is each directory of the fixture tree that no reader names, itself or a
// path under it. Every fixture is there to be read, so one with no reader seen means the scan
// missed its reader.
func fixturesWithNoReader(t *testing.T, root string, readers []goReader) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, fixtureTree))
	if err != nil {
		t.Fatal(err)
	}
	var unread []string
	for _, e := range entries {
		dir := fixtureTree + e.Name()
		if e.IsDir() && !slices.ContainsFunc(readers, func(r goReader) bool { return r.path == dir || strings.HasPrefix(r.path, dir+"/") }) {
			unread = append(unread, dir)
		}
	}
	return unread
}

// aFileAt is the path itself when it is a file, or a regular file under it when it is a directory.
func aFileAt(t *testing.T, root, rel string) string {
	t.Helper()
	tree := os.DirFS(root)
	var found string
	err := fs.WalkDir(tree, rel, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if found == "" && d.Type().IsRegular() {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == "" {
		t.Fatalf("%s holds no file", rel)
	}
	return found
}

// runsPackage is whether the plan's go check runs pkg: the whole gate, the package named, or a
// tree holding it.
func runsPackage(p *plan, pkg string) bool {
	if len(p.goFull) > 0 {
		return true
	}
	return slices.ContainsFunc(p.goPackages, func(named string) bool {
		tree, isTree := strings.CutSuffix(named, "/...")
		return named == pkg || isTree && (pkg == tree || strings.HasPrefix(pkg, tree+"/"))
	})
}

// A changed shell script runs the Go tests that read it, never the whole Go gate. The plan's
// "check go" line says neither, so the suite scripts/test-qa-changed.bash cannot see it. The trees
// table, which can change every gate, is the contrast that keeps this test able to fail.
func TestAShellScriptRunsOnlyTheGoTestsThatReadIt(t *testing.T) {
	planFor := func(rel string) *plan {
		s := realSession(t)
		if err := s.classify(t.Context(), collected{existing: []string{rel}}); err != nil {
			t.Fatal(err)
		}
		return s.plan
	}
	p := planFor("scripts/qa-bash.bash")
	if len(p.goFull) > 0 || p.checks["go"] == nil || !slices.Contains(p.goPackages, "qa/all") {
		t.Errorf("go check planned: %t, whole gate for %v, packages %v; want the readers alone, qa/all among them",
			p.checks["go"] != nil, p.goFull, p.goPackages)
	}
	if len(planFor("scripts/qa-trees.tsv").goFull) == 0 {
		t.Error("scripts/qa-trees.tsv no longer runs the whole gate, so this test needs another contrast")
	}
}

// A fixture a Go test reads by path is routed to that test's package, so a change to the fixture
// alone runs the test: go-qa's diff mode sees only src-go/, and a fixture edit that breaks its
// rule's proof would otherwise pass diff-mode QA (issue #670). The reverse check,
// TestEveryRealGoReaderOfARoutedFileIsNamedOnItsRow, judges only files a row already routes.
func TestEveryFixtureAGoTestReadsIsRoutedToItsPackage(t *testing.T) {
	t.Parallel()
	s := realSession(t)
	readers := goFixtureReaders(t, s.root)
	unread := fixturesWithNoReader(t, s.root, readers)
	if len(unread) > 0 {
		t.Fatalf("no Go test is seen to name these fixture directories: %v. Either the scan has stopped finding a form a test names them in, or a reader builds the path from a variable; name the reader so the scan sees it", unread)
	}
	t.Logf("%d fixture reads by Go tests, every directory under %s read", len(readers), fixtureTree)
	kept := s.plan
	defer func() { s.plan = kept }()
	for _, r := range readers {
		file := aFileAt(t, s.root, r.path)
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{file}}); err != nil {
			t.Fatal(err)
		}
		if s.plan.checks["go"] == nil || !runsPackage(s.plan, r.pkg) {
			t.Errorf("%s is named by package %s, but no row of scripts/qa-routing.tsv sends a change to %s to the go check with that package", r.path, r.pkg, file)
		}
	}
}

func TestAJoinOfLiteralsNamesTheRepositoryPathItBuilds(t *testing.T) {
	body := `var a = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-x")
var b = os.DirFS(filepath.Join("..", "..", "scripts", "qa-routing.tsv"))
var c = filepath.Join(root, "tests", "fixtures")
var d = path.Join("src", "x")
var e = filepath.Join("..", "..", "tests", "fixtures", name)`
	got := goJoinedPaths(body)
	// A Join that ends in a variable names only the literal part, the fixture tree itself, which
	// no fixture directory matches: fixturesWithNoReader then reports the directory it reads.
	want := []string{"tests/fixtures/ansible-x", "scripts/qa-routing.tsv", "tests/fixtures"}
	if !slices.Equal(got, want) {
		t.Fatalf("joined paths %q, want %q", got, want)
	}
}

func TestATreeEntryRunsThePackagesUnderIt(t *testing.T) {
	p := &plan{goPackages: []string{"qa/..."}}
	if !runsPackage(p, "qa/ansible") || !runsPackage(p, "qa") || runsPackage(p, "qaother/x") {
		t.Fatal("a tree entry runs exactly the packages under it")
	}
	if runsPackage(&plan{goPackages: []string{"qa/ansible"}}, "qa/ansiblepause") {
		t.Fatal("a named package is not a prefix of another")
	}
	if !runsPackage(&plan{goFull: []string{"x"}}, "anything") {
		t.Fatal("the whole gate runs every package")
	}
}
