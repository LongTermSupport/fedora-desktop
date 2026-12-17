package changed

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fixtureNames finds a fixture directory a Go test names by path: as the words of a
// filepath.Join ("tests", "fixtures", "<dir>") or as one slash path ("tests/fixtures/<dir>").
var fixtureNames = []*regexp.Regexp{
	regexp.MustCompile(`"tests"\s*,\s*"fixtures"\s*,\s*"([A-Za-z0-9._-]+)"`),
	regexp.MustCompile(`tests/fixtures/([A-Za-z0-9._-]+)`),
}

// fixtureReader is a fixture directory and the src-go package (relative to src-go) whose test
// names it.
type fixtureReader struct {
	dir, pkg, test string
}

// fixtureReaders is every fixture directory of the fixtures tree that a Go test of either module
// in the src-go tree names by path, with the package of that test. A name with no such directory
// is not a read.
func fixtureReaders(t *testing.T, srcGo, fixtures fs.FS) []fixtureReader {
	t.Helper()
	var out []fixtureReader
	err := fs.WalkDir(srcGo, ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && rel != "." && (d.Name() == "vendor" || d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")):
			return fs.SkipDir
		case d.IsDir() || !strings.HasSuffix(d.Name(), "_test.go"):
			return nil
		}
		body, err := fs.ReadFile(srcGo, rel)
		if err != nil {
			return err
		}
		for _, r := range namedFixtures(string(body), rel, fixtures) {
			if !slices.ContainsFunc(out, func(o fixtureReader) bool { return o.dir == r.dir && o.pkg == r.pkg }) {
				out = append(out, r)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// namedFixtures is each fixture directory the test file at rel names that the fixtures tree holds.
func namedFixtures(body, rel string, fixtures fs.FS) []fixtureReader {
	var out []fixtureReader
	for _, re := range fixtureNames {
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			if info, err := fs.Stat(fixtures, m[1]); err == nil && info.IsDir() {
				out = append(out, fixtureReader{dir: m[1], pkg: path.Dir(rel), test: rel})
			}
		}
	}
	return out
}

// firstFile is a regular file in dir, as a path from the repository root.
func firstFile(t *testing.T, root, dir string) string {
	t.Helper()
	var found string
	err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if found == "" && d.Type().IsRegular() {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			found = filepath.ToSlash(rel)
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == "" {
		t.Fatalf("%s holds no file", dir)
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

// A fixture directory a Go test reads by path is routed to that test's package, so a change to
// the fixture alone runs the test that proves its rule: go-qa's diff mode sees only src-go/, and
// a fixture edit that breaks its rule's proof would otherwise pass diff-mode QA (issue #670).
func TestEveryFixtureAGoTestReadsIsRoutedToItsPackage(t *testing.T) {
	s := realSession(t)
	readers := fixtureReaders(t, os.DirFS(filepath.Join(s.root, "src-go")), os.DirFS(filepath.Join(s.root, "tests", "fixtures")))
	if len(readers) < 20 {
		t.Fatalf("found %d fixture directories read by Go tests, want the twenty or more the tree holds: the scan has stopped finding them", len(readers))
	}
	kept := s.plan
	defer func() { s.plan = kept }()
	for _, r := range readers {
		file := firstFile(t, s.root, path.Join("tests", "fixtures", r.dir))
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{file}}); err != nil {
			t.Fatal(err)
		}
		if s.plan.checks["go"] == nil || !runsPackage(s.plan, r.pkg) {
			t.Errorf("tests/fixtures/%s is read by %s, but no row of scripts/qa-routing.tsv sends a change to it to the go check with package %s", r.dir, r.test, r.pkg)
		}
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
