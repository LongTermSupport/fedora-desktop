package repofiles

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/discovery"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

const trees = "shell\tuntracked\nshell\tboth\npython\tuntracked\npython\tboth\n"

// world is a tree on disk and a fake git that lists what the test tracked in it.
type world struct {
	t       *testing.T
	root    string
	tracked []string
	deleted []string
	// cut, when set, is the answer to every listing in place of the files.
	cut *proc.Result
}

func newWorld(t *testing.T, tracked ...string) *world {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, root: root, tracked: tracked}
	w.write("scripts/qa-trees.tsv", trees)
	for _, rel := range tracked {
		w.write(rel, "text\n")
	}
	return w
}

func (w *world) write(rel, text string) {
	w.t.Helper()
	file := filepath.Join(w.root, rel)
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// Run implements proc.Runner as the git commands discovery asks.
func (w *world) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	if w.cut != nil && slices.Contains(c.Argv, "ls-files") {
		return *w.cut, nil
	}
	switch strings.Join(c.Argv, " ") {
	case "git rev-parse --show-toplevel":
		return proc.Result{Stdout: c.Dir + "\n"}, nil
	case "git ls-files -z", "git ls-files -z --cached --others --exclude-standard":
		return proc.Result{Stdout: strings.Join(w.tracked, "\x00") + "\x00"}, nil
	case "git ls-files -z --deleted":
		return proc.Result{Stdout: strings.Join(w.deleted, "\x00")}, nil
	}
	return proc.Result{}, errors.New("unexpected command " + strings.Join(c.Argv, " "))
}

func (w *world) want(name string, want ...string) {
	w.t.Helper()
	got, err := List(w, w.root, name)
	if err != nil {
		w.t.Fatalf("%s: %v", name, err)
	}
	if !slices.Equal(got, want) {
		w.t.Fatalf("%s\n got  %q\n want %q", name, got, want)
	}
}

func TestPlaybooksAndHelperTests(t *testing.T) {
	w := newWorld(t, "playbooks/a.yml", "playbooks/imports/b.yaml", "playbooks/c.txt", "roles/d.yml",
		"tests/helpers/test_a.py", "tests/helpers/sub/test_b.py", "tests/helpers/conftest.py",
		"tests/helpers/helper_test.py", "tests/other/test_c.py", "playbooks/both/e.yml", "tests/helpers/both/test_f.py")
	w.want("tracked-playbooks", "playbooks/a.yml", "playbooks/both/e.yml", "playbooks/imports/b.yaml")
	w.want("tracked-helper-tests", "tests/helpers/both/test_f.py", "tests/helpers/sub/test_b.py", "tests/helpers/test_a.py")
}

// The plan tests are the tracked test_*.py under an active plan folder, less a deleted one; the
// list may be empty.
func TestPlanTests(t *testing.T) {
	w := newWorld(t, "CLAUDE/Plan/00161-a/test_a.py", "CLAUDE/Plan/00161-a/sub/test_b.py", "CLAUDE/Plan/00161-a/a_test.py",
		"CLAUDE/Plan/Completed/00100-old/test_c.py", "CLAUDE/Plan/test_tooling.py", "CLAUDE/Plan/00162-gone/test_d.py")
	w.deleted = []string{"CLAUDE/Plan/00162-gone/test_d.py"}
	w.want("tracked-plan-tests", "CLAUDE/Plan/00161-a/sub/test_b.py", "CLAUDE/Plan/00161-a/test_a.py")
	newWorld(t, "README").want("tracked-plan-tests")
}

func TestAnEmptyListOfOursIsABrokenDiscovery(t *testing.T) {
	w := newWorld(t, "README")
	for _, name := range []string{"tracked-playbooks", "tracked-helper-tests"} {
		if got, err := List(w, w.root, name); err == nil || !strings.HasPrefix(err.Error(), "found 0 tracked ") || got != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

// A list that prints absolute paths is given relative to the root, less this repository's ungated
// trees.
func TestAnAbsoluteListIsGivenRelative(t *testing.T) {
	newWorld(t, "a.bash", "sub/sp ace.bash", "both/c.bash").want("shell", "a.bash", "sub/sp ace.bash")
}

// Discovery prints paths under the resolved root, so a root given through a link would leave each of
// them absolute.
func TestAPathOutsideTheRootAsGivenIsRefused(t *testing.T) {
	w := newWorld(t, "a.bash")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(w.root, link); err != nil {
		t.Fatal(err)
	}
	if got, err := List(w, link, "shell"); err == nil || !strings.Contains(err.Error(), "outside the repository root") || got != nil {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAnUnknownListIsRefused(t *testing.T) {
	w := newWorld(t, "a.bash")
	if _, err := List(w, w.root, "nope"); err == nil || !strings.HasPrefix(err.Error(), "unknown list 'nope'") {
		t.Fatalf("got %v", err)
	}
}

// A listing git did not end by itself is no list, whatever status and files came with it.
func TestAGitListingThatWasCutShortIsRefused(t *testing.T) {
	const left, late = "left a process holding its output open", "did not finish within"
	for _, c := range []struct {
		cut  proc.Result
		want string
	}{
		{proc.Result{Leftover: true}, left},
		{proc.Result{Code: 128, Leftover: true}, left},
		{proc.Result{TimedOut: true}, late},
		{proc.Result{Code: -1, TimedOut: true}, late},
	} {
		w := newWorld(t, "a.bash")
		c.cut.Stdout = "a.bash\x00"
		w.cut = &c.cut
		if got, err := List(w, w.root, "shell"); err == nil || !strings.Contains(err.Error(), c.want) || got != nil {
			t.Errorf("exit %d: want %q, got %q, %v", c.cut.Code, c.want, got, err)
		}
	}
}

func TestIsPlanTest(t *testing.T) {
	for rel, want := range map[string]bool{
		"CLAUDE/Plan/00161-a/test_one.py":           true,
		"CLAUDE/Plan/00161-a/sub/test_one.py":       true,
		"CLAUDE/Plan/Completed/00100-old/test_x.py": false,
		"CLAUDE/Plan/test_x.py":                     false,
		"CLAUDE/Plan/notaplan/test_x.py":            false,
		"CLAUDE/Plan/00161-/test_x.py":              false,
		"CLAUDE/Plan/00161-a/one_test.py":           false,
		"CLAUDE/Plan/00161-a/test_one.pyc":          false,
		"tests/helpers/x/test_y.py":                 false,
		"CLAUDE/Plan/00161-a":                       false,
	} {
		if got := IsPlanTest(rel); got != want {
			t.Errorf("IsPlanTest(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestTheUsageNamesEachOfOurLists(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := discovery.Main([]string{"--help"}, Env(&out, &errOut, "/", proc.OS{})); code != discovery.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for name := range extra() {
		if !strings.Contains(out.String(), "\n  "+name+" ") {
			t.Errorf("the usage does not name %s", name)
		}
	}
}

// On this repository every tracked file of a kind is in the published list of that kind, and our
// own lists find something.
func TestTheRealTreeListsAgreeWithGit(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		t.Fatal(err)
	}
	list := func(name string) []string {
		t.Helper()
		got, err := List(proc.OS{}, root, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return got
	}
	for published, tracked := range map[string]string{"shell": "tracked-shell", "python": "tracked-python"} {
		found := list(published)
		for _, rel := range list(tracked) {
			if !slices.Contains(found, rel) {
				t.Errorf("%s misses the tracked file %s", published, rel)
			}
		}
	}
	for _, name := range []string{"tracked-playbooks", "tracked-helper-tests"} {
		if len(list(name)) == 0 {
			t.Errorf("%s is empty on this repository", name)
		}
	}
}
