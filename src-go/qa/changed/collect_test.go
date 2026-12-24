package changed

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// gitIn runs git in dir for a test fixture, failing the test on any error.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: argv, Dir: dir, Env: []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v %+v", args, err, res)
	}
	return strings.TrimSpace(res.Stdout)
}

// initFixture makes dir a repository that ignores only what the fixture's own .gitignore says.
// GIT_CONFIG_GLOBAL=/dev/null does not reach the default excludes file: git still reads
// $XDG_CONFIG_HOME/git/ignore (or ~/.config/git/ignore), so a machine that ignores, say,
// untracked/ would hide fixture files. The repository's own setting outranks that default.
func initFixture(t *testing.T, dir string) {
	t.Helper()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "core.excludesFile", "/dev/null")
}

// scratchRepo is a committed repository with one kept file, one to delete and an ignored name.
func scratchRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	initFixture(t, dir)
	writeFile(t, dir, ".gitignore", "ignored.bash\n")
	writeFile(t, dir, "kept.bash", "#!/usr/bin/bash\n:\n")
	writeFile(t, dir, "gone.bash", "#!/usr/bin/bash\n:\n")
	seedRuleGates(t, dir)
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func sessionAt(t *testing.T, root string) *session {
	t.Helper()
	return &session{env: Env{Getenv: noEnv, Umask: keepUmask, Runner: proc.OS{}, Stderr: &strings.Builder{}}, root: root, scripts: filepath.Join(root, "scripts")}
}

func TestCollectGitFindsModifiedUntrackedAndDeletedButNotIgnored(t *testing.T) {
	dir := scratchRepo(t)
	writeFile(t, dir, "kept.bash", "#!/usr/bin/bash\n: changed\n")
	if err := os.Remove(filepath.Join(dir, "gone.bash")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "new.py", "x = 1\n")
	writeFile(t, dir, "ignored.bash", ":\n")
	got, err := sessionAt(t, dir).collectGit(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.existing, []string{"kept.bash", "new.py"}) || !reflect.DeepEqual(got.deleted, []string{"gone.bash"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCollectGitBaseCoversCommittedChanges(t *testing.T) {
	dir := scratchRepo(t)
	base := gitIn(t, dir, "rev-parse", "HEAD")
	writeFile(t, dir, "kept.bash", ":\n: more\n")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "second")
	s := sessionAt(t, dir)
	clean, err := s.collectGit(context.Background(), "HEAD")
	if err != nil || len(clean.existing)+len(clean.deleted) != 0 {
		t.Fatalf("a clean tree: %+v %v", clean, err)
	}
	got, err := s.collectGit(context.Background(), base)
	if err != nil || !reflect.DeepEqual(got.existing, []string{"kept.bash"}) {
		t.Fatalf("got %+v %v", got, err)
	}
}

// A name is new to the base however it got there: a new file, a rename, a copy, or a file that was
// ignored until now. An edited file is not.
func TestCollectGitSaysWhichFilesTheBaseLacks(t *testing.T) {
	dir := scratchRepo(t)
	writeFile(t, dir, "ignored.bash", ":\n")
	body, err := os.ReadFile(filepath.Join(dir, "gone.bash"))
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "config", "diff.renames", "copies")
	gitIn(t, dir, "mv", "gone.bash", "moved.bash")
	writeFile(t, dir, "copied.bash", string(body))
	gitIn(t, dir, "add", "-f", "ignored.bash", "copied.bash")
	writeFile(t, dir, "kept.bash", ":\n: more\n")
	writeFile(t, dir, "new.py", "x = 1\n")
	got, err := sessionAt(t, dir).collectGit(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"copied.bash", "ignored.bash", "moved.bash", "new.py"}; !reflect.DeepEqual(got.added, want) {
		t.Fatalf("added %v, want %v (all: %+v)", got.added, want, got)
	}
}

func TestCollectGitFailureIsAnErrorNotAnEmptyList(t *testing.T) {
	dir := scratchRepo(t)
	_, err := sessionAt(t, dir).collectGit(context.Background(), "nosuchref")
	if err == nil || !strings.Contains(err.Error(), "cannot list changed files vs nosuchref") {
		t.Fatalf("a bad ref must fail loudly: %v", err)
	}
	_, err = sessionAt(t, t.TempDir()).collectGit(context.Background(), "HEAD")
	if err == nil {
		t.Fatal("a directory with no repository must fail loudly")
	}
}

func TestCollectGitNotesWhatIsNotARegularFile(t *testing.T) {
	dir := scratchRepo(t)
	if err := os.Symlink("nowhere", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "emptydir"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "real.md", "# x\n")
	got, err := sessionAt(t, dir).collectGit(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.existing, []string{"real.md"}) {
		t.Fatalf("got %+v", got)
	}
	if len(got.notes) != 1 || !strings.Contains(got.notes[0], "dangling") {
		t.Fatalf("a dropped path is named, not silent: %v", got.notes)
	}
}

// changingTree is a git whose tree moves between two calls: gone.bash is there for the first diff
// and deleted for every later one.
type changingTree struct{ diffs int }

func (c *changingTree) Run(_ context.Context, cmd proc.Cmd) (proc.Result, error) {
	if cmd.Argv[1] == "rev-parse" {
		return proc.Result{Stdout: cmd.Dir + "\n"}, nil // the root is its work tree's top level
	}
	if cmd.Argv[1] != "diff" {
		return proc.Result{}, nil
	}
	c.diffs++
	if c.diffs == 1 {
		return proc.Result{Stdout: "M\x00gone.bash\x00A\x00new.bash\x00"}, nil
	}
	return proc.Result{Stdout: "D\x00gone.bash\x00"}, nil
}

// The lists come from one answer of git, so an edit made meanwhile cannot make them disagree.
func TestCollectGitTakesEveryListFromOneDiff(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "gone.bash", ":\n")
	writeFile(t, root, "new.bash", ":\n")
	git := &changingTree{}
	s := &session{env: Env{Getenv: noEnv, Umask: keepUmask, Runner: git}, root: root}
	got, err := s.collectGit(context.Background(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	want := collected{existing: []string{"gone.bash", "new.bash"}, added: []string{"new.bash"}}
	if git.diffs != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("%d diffs, got %+v, want %+v", git.diffs, got, want)
	}
}

func TestByStatusRefusesWhatItCannotRead(t *testing.T) {
	for diff, want := range map[string]string{"M\x00a\x00D\x00": "without a path", "R100\x00a\x00": "unknown status"} {
		if _, _, _, err := byStatus(diff); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", diff, err)
		}
	}
}

func TestCollectGitReportsEachGitFailure(t *testing.T) {
	for _, failing := range []string{"git diff --name-status -z --no-renames", "git ls-files"} {
		runner := &scriptedRunner{replies: map[string]proc.Result{failing: {Stderr: "fatal: boom", Code: 128}}}
		s := &session{env: Env{Getenv: noEnv, Umask: keepUmask, Runner: runner}, root: t.TempDir()}
		if _, err := s.collectGit(context.Background(), "HEAD"); err == nil || !strings.Contains(err.Error(), "fatal: boom") {
			t.Errorf("%s: %v", failing, err)
		}
	}
	s := &session{env: Env{Getenv: noEnv, Umask: keepUmask, Runner: failingRunner{}}, root: t.TempDir()}
	if _, err := s.collectGit(context.Background(), "HEAD"); err == nil {
		t.Fatal("a git that cannot start must be an error")
	}
}

func TestCollectExplicitNormalisesAndDeduplicates(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "scripts/a.bash", ":\n")
	writeFile(t, root, "b.md", "x\n")
	s := &session{root: root, env: Env{Stderr: &strings.Builder{}}}
	got, err := s.collectExplicit([]string{"./scripts/a.bash", "scripts/a.bash", filepath.Join(root, "b.md"), "scripts/../b.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.existing, []string{"scripts/a.bash", "b.md"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCollectExplicitRefusesWhatIsOutsideOrNotAFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "d/x", "x\n")
	s := &session{root: root, env: Env{Stderr: &strings.Builder{}}}
	for name, arg := range map[string]string{
		"outside by ..":  "../etc/passwd",
		"outside by abs": "/etc/passwd",
		"the root":       ".",
		"a directory":    "d",
	} {
		if _, err := s.collectExplicit([]string{arg}); err == nil {
			t.Errorf("%s: %q was accepted", name, arg)
		}
	}
}

func TestCollectExplicitDropsAMissingPathWithAWordWhenOthersExist(t *testing.T) {
	var errBuf strings.Builder
	root := t.TempDir()
	writeFile(t, root, "a.bash", ":\n")
	s := &session{root: root, env: Env{Stderr: &errBuf}}
	got, err := s.collectExplicit([]string{"no/such/file.bash", "a.bash"})
	if err != nil || !reflect.DeepEqual(got.existing, []string{"a.bash"}) {
		t.Fatalf("got %+v %v", got, err)
	}
	if !strings.Contains(errBuf.String(), "no/such/file.bash") {
		t.Fatalf("the drop must be said: %q", errBuf.String())
	}
}

// A list in which no file exists is a typo, not "nothing to check" (SPEC-qa-changed.md B28).
func TestCollectExplicitRefusesAListWhereNoFileExists(t *testing.T) {
	var errBuf strings.Builder
	s := &session{root: t.TempDir(), env: Env{Stderr: &errBuf}}
	_, err := s.collectExplicit([]string{"no/such/file.bash", "typo.md"})
	if err == nil || !strings.Contains(err.Error(), "names no existing file") {
		t.Fatalf("want a names-no-existing-file error, got %v", err)
	}
}
