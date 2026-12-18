package extractedtrees

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repoRoot is the repository root from this package's directory.
const repoRoot = "../../.."

// readerRoots are where a file that reads data at run time lives: the plays, their tasks and
// files, the helpers and scripts, the plan folders' scripts, and this module's Go outside its
// tests. Tests are not run-time readers: a test that holds a frozen copy against a live one
// leaves with the copy.
var readerRoots = []string{"playbooks", "tasks", "files", "helpers", "scripts", "CLAUDE/Plan", "src-go", "run.bash", "vault.bash"}

// notReaderDirs are trees under readerRoots that hold no run-time reader of this checkout.
var notReaderDirs = []string{"CLAUDE/Plan/Completed", "src-go/vendor", ".git", "node_modules", "untracked", "__pycache__"}

// pathSep is what may stand between two segments of a path a reader spells: a slash, or a
// separator of joined parts ("src-go" / "internal", os.path.join(..., "src-go", "internal")).
const pathSep = `[\s"']*[/,][\s"']*`

// frozenPathPattern matches a repository path however a reader spells its segments.
func frozenPathPattern(rel string) *regexp.Regexp {
	segs := strings.Split(rel, "/")
	for i, s := range segs {
		segs[i] = regexp.QuoteMeta(s)
	}
	return regexp.MustCompile(`(^|[^A-Za-z0-9_.-])` + strings.Join(segs, pathSep) + `($|[^A-Za-z0-9_.-]|\.($|[^A-Za-z0-9_-]))`)
}

func TestAFrozenPathIsFoundHoweverItsSegmentsAreJoined(t *testing.T) {
	p := frozenPathPattern("src-go/internal/lightning/team-defaults.json")
	for _, in := range []string{
		`lookup('ansible.builtin.file', root_dir ~ '/src-go/internal/lightning/team-defaults.json')`,
		`ROOT / "src-go" / "internal" / "lightning" / "team-defaults.json")`,
		`os.path.join(REPO_ROOT, "src-go", "internal", "lightning", "team-defaults.json")`,
		"Path(root)\n    / \"src-go\" / \"internal\"\n    / \"lightning\" / \"team-defaults.json\"",
		`F="${ROOT}/src-go/internal/lightning/team-defaults.json"`,
	} {
		if !p.MatchString(in) {
			t.Errorf("missed %q", in)
		}
	}
	for _, in := range []string{
		`src-go/internal/lightning/team-defaults.json.bak`,
		`src-go/internal/lightning/other.json`,
		`vars/lightning-team-defaults.json`,
		`xsrc-go/internal/lightning/team-defaults.json`,
	} {
		if p.MatchString(in) {
			t.Errorf("took %q for the frozen file", in)
		}
	}
}

// frozenDataFiles are the files under the listed trees that are no Go source, from the root.
func frozenDataFiles(t *testing.T, trees []string) []string {
	t.Helper()
	var out []string
	for _, tree := range trees {
		err := filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(tree)), func(p string, d fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			if err != nil {
				return err
			}
			if d.Type().IsRegular() && !strings.HasSuffix(p, ".go") {
				rel, relErr := filepath.Rel(repoRoot, p)
				if relErr != nil {
					return relErr
				}
				out = append(out, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", tree, err)
		}
	}
	return out
}

// readerFiles are the files a run-time reader may be in: under readerRoots, outside every listed
// tree and notReaderDirs, not a Go test and not a markdown document (a mention, not a read).
func readerFiles(t *testing.T, trees []string) []string {
	t.Helper()
	skip := append(slices.Clone(notReaderDirs), trees...)
	var out []string
	for _, root := range readerRoots {
		err := filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(root)), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, relErr := filepath.Rel(repoRoot, p)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			switch {
			case d.IsDir() && skipped(skip, rel):
				return filepath.SkipDir
			case isReader(d, rel):
				out = append(out, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("%s: %v", root, err)
		}
	}
	return out
}

// skipped is whether a directory is one of the trees no reader is looked for in, by its path or,
// for a name such as node_modules, wherever it is.
func skipped(skip []string, rel string) bool {
	return slices.ContainsFunc(skip, func(s string) bool { return rel == s || path.Base(rel) == s })
}

// notReaderFiles name paths without reading them: the routing table routes a change to a path to
// the checks that judge it.
var notReaderFiles = []string{"scripts/qa-routing.tsv"}

// isReader is whether a file may read data at run time: a regular file that is no test (a Go
// test, a Python test_*.py, a scripts/test-*.bash suite), no markdown document and no file that
// only names paths.
func isReader(d fs.DirEntry, rel string) bool {
	base := path.Base(rel)
	switch {
	case !d.Type().IsRegular(), slices.Contains(notReaderFiles, rel):
		return false
	case strings.HasSuffix(rel, "_test.go"), strings.HasSuffix(rel, ".md"):
		return false
	case strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"):
		return false
	case strings.HasPrefix(rel, "scripts/test-"):
		return false
	}
	return true
}

// TestNoRunTimeReaderReadsDataUnderAFrozenTree holds issue #677's class: a play, task, helper,
// script or command that reads a data file kept under a tree moved to its own repository breaks
// when the tree is deleted, and cannot be given a change to the data meanwhile (the freeze gate
// refuses it). Such a file moves to a home this repository owns first, with every reader.
func TestNoRunTimeReaderReadsDataUnderAFrozenTree(t *testing.T) {
	table, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(TablePath)))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(string(table))
	if err != nil {
		t.Fatal(err)
	}
	trees := make([]string, 0, len(rows))
	for _, r := range rows {
		trees = append(trees, r.Tree)
	}
	data := frozenDataFiles(t, trees)
	readers := readerFiles(t, trees)
	if len(readers) == 0 {
		t.Fatal("no reader file found: the walk is wrong")
	}
	patterns := make([]*regexp.Regexp, len(data))
	for i, d := range data {
		patterns[i] = frozenPathPattern(d)
	}
	for _, r := range readers {
		text, readErr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(r)))
		if readErr != nil {
			t.Fatalf("%s: %v", r, readErr)
		}
		for i, d := range data {
			// A path is matched only where its last segment is spelt, so a file without it is
			// passed over before the pattern, which is far slower, is run.
			if bytes.Contains(text, []byte(path.Base(d))) && patterns[i].Match(text) {
				t.Errorf("%s reads %s, which is under a tree moved to its own repository (%s): move the file to a home this repository owns, with every reader (issue #677)", r, d, TablePath)
			}
		}
	}
	t.Logf("%d data files under frozen trees, %d reader files searched", len(data), len(readers))
}
