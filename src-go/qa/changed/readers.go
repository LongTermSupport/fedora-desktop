package changed

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
)

// A Python test that reads a tracked file other than its own subject (a doc, a Dockerfile, a
// workflow, a pin file, a table) is run when that file changes, as a bash suite that names a
// file is (issue 334): a helper test module by name in unit-tests, a plan folder's test by the
// plan-tests gate, which runs every plan folder's tests. A module reads a changed file when its
// code names the file's path whole in a string (pyMentions; a docstring is prose, not a read) or builds a path that is the file or a directory
// holding it (pyReaches). A test that builds the path at run time from data no scan can read
// takes an explicit unit-tests:<module> row in scripts/qa-routing.tsv instead.

// testReader is a Python test module and what it reads.
type testReader struct {
	rel    string
	module string // the dotted helper test module; empty for a plan folder's test
	// mentions are the paths its code names whole in a string (pyMentions), reaches those it
	// builds (pyReaches).
	mentions map[string]bool
	reaches  []string
}

// planTree holds the plan folders, whose own tests repofiles.IsPlanTest names.
const planTree = "CLAUDE/Plan"

// testRoots are the directories whose test_*.py modules a gate runs.
var testRoots = []string{"tests/helpers", planTree}

// loadTestReaders is every helper test module and every active plan folder's test module.
func (s *session) loadTestReaders() ([]testReader, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, fmt.Errorf("cannot open the repository root: %w", err)
	}
	var out []testReader
	for _, top := range testRoots {
		found, err := walkTests(root.FS(), top)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("cannot list the Python tests under %s: %w", top, err), root.Close())
		}
		out = append(out, found...)
	}
	if err := root.Close(); err != nil {
		return nil, fmt.Errorf("cannot close the repository root: %w", err)
	}
	return out, nil
}

// walkTests is the test modules under top; a top that is not there holds none.
func walkTests(fsys fs.FS, top string) ([]testReader, error) {
	var out []testReader
	err := fs.WalkDir(fsys, top, func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil && errors.Is(err, fs.ErrNotExist) && rel == top:
			return fs.SkipDir
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == "__pycache__" || strings.HasPrefix(d.Name(), ".")):
			return fs.SkipDir
		case !d.Type().IsRegular():
			return nil
		}
		module, ok := testModuleOf(top, rel)
		if !ok {
			return nil
		}
		body, err := fs.ReadFile(fsys, rel)
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", rel, err)
		}
		out = append(out, testReader{rel: rel, module: module, mentions: pyMentions(string(body)), reaches: pyReaches(string(body), rel)})
		return nil
	})
	return out, err
}

// testModuleOf is whether the file is a test module a gate runs, and its dotted name when it is
// a helper test (a plan folder's test has none: the plan-tests gate runs it).
func testModuleOf(top, rel string) (string, bool) {
	switch {
	case top == planTree:
		return "", repofiles.IsPlanTest(rel)
	case strings.HasPrefix(path.Base(rel), "test_") && path.Ext(rel) == ".py":
		return moduleName(rel), true
	}
	return "", false
}

// reads is whether the test reads the file: it names it whole, or builds a path that holds it.
func (r testReader) reads(rel string) bool {
	return rel != r.rel && (r.mentions[rel] || slices.ContainsFunc(r.reaches, func(p string) bool { return reached(p, rel) }))
}

// selectReaders runs the Python tests that read a changed file (existing or deleted), and
// counts each such file covered.
func (s *session) selectReaders() error {
	changed := slices.Concat(s.plan.existing, s.plan.deleted)
	if len(changed) == 0 {
		return nil
	}
	readers := s.readers
	if !s.readersLoaded {
		var err error
		if readers, err = s.loadTestReaders(); err != nil {
			return err
		}
	}
	for _, r := range readers {
		var read []string
		for _, f := range changed {
			if r.reads(f) {
				read = append(read, f)
				s.plan.covered[f] = true
			}
		}
		if len(read) == 0 {
			continue
		}
		name := r.module
		if name == "" {
			name = r.rel + " (plan-tests)"
			s.plan.add("plan-tests", "", "")
		} else {
			s.plan.add(unitTestsID, r.module, "")
		}
		s.plan.notes = append(s.plan.notes, fmt.Sprintf("%s reads %s", name, strings.Join(read, ", ")))
	}
	return nil
}
