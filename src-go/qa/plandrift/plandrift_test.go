package plandrift

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

const planDir = "CLAUDE/Plan/00007-thing"

const planOpen = `# Plan 00007: thing

## Tasks

### Phase 1

- [x] ✅ **Task 1.1**: built
- [ ] ⬜ **Task 2.1**: the phase another line builds
- [ ] ⬜ **Task 2.2**: still open everywhere
- [ ] ⬜ an unlabelled task
- [x] ✅ **Owner question**: one
- [ ] ⬜ **Owner question**: two
`

const planTicked = `# Plan 00007: thing

## Tasks

### Phase 1

- [x] ✅ **Task 1.1**: built
- [x] ✅ **Task 2.1**: the phase another line builds. **Built** (ccy 3.1.2)
- [ ] ⬜ **Task 2.2**: still open everywhere
- [x] ✅ an unlabelled task
- [x] ✅ **Owner question**: one
- [x] ✅ **Owner question**: two
`

// fixture is a repository whose origin/F44 (the default line) and work tree hold planOpen with
// one journal entry. It returns the root and a function that runs git there.
func fixture(t *testing.T) (string, func(args ...string) string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		res, err := proc.OS{}.Run(t.Context(), proc.Cmd{
			Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "core.hooksPath=/dev/null"}, args...),
			Dir:  root,
			Env:  []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
		})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %v: %v %s", args, err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	git("init", "-q", "-b", "work")
	write(t, root, planDir+"/PLAN.md", planOpen)
	write(t, root, planDir+"/JOURNAL/2026-12-01/100000Z-action-aaaaaa.md", "entry one\n")
	write(t, root, "CLAUDE/Plan/00008-other/PLAN.md", planOpen)
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	git("update-ref", "refs/remotes/origin/F44", "HEAD")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/F44")
	return root, git
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// buildOnLine commits, on a side branch from the work tree's HEAD, the plan ticked and a second
// journal entry, points refs/remotes/origin/<line> at it, and returns the work tree to HEAD.
func buildOnLine(t *testing.T, root string, git func(...string) string, line string) string {
	t.Helper()
	git("checkout", "-q", "-b", "side-"+strings.ReplaceAll(line, "/", "-"))
	write(t, root, planDir+"/PLAN.md", planTicked)
	write(t, root, planDir+"/JOURNAL/2026-12-02/090000Z-action-bbbbbb.md", "entry two\n")
	git("add", "-A")
	git("commit", "-q", "-m", "build phase 2")
	tip := git("rev-parse", "HEAD")
	git("update-ref", "refs/remotes/origin/"+line, tip)
	git("checkout", "-q", "work")
	return tip
}

type outcome struct {
	code   ExitCode
	out    string
	errOut string
}

func run(t *testing.T, root string, args ...string) outcome {
	t.Helper()
	var out, errOut bytes.Buffer
	env := Env{
		Stdout: &out,
		Stderr: &errOut,
		Cwd:    root,
		Git:    testGit,
	}
	code := Main(args, env)
	return outcome{code, out.String(), errOut.String()}
}

// testGit is OSGit with the machine's git configuration kept out.
func testGit(dir, stdin string, args ...string) (string, error) {
	return gitWith(dir, stdin, []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, args...)
}

// The incident, red: another long-lived line ticked Task 2.1 and journalled it; this tree, on
// the default line's copy, shows it open. The report names the plan, the line, the task and the
// entry.
func TestAnotherLineAheadOnAPlanIsReported(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F44-arm")
	got := run(t, root)
	if got.code != ExitDrift {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{
		"Plan 00007 (00007-thing)", "origin/F44-arm",
		"1 journal entry this tree lacks", "JOURNAL/2026-12-02/090000Z-action-bbbbbb.md",
		"ticked there, open here: Task 2.1; an unlabelled task",
	} {
		if !strings.Contains(got.out, want) {
			t.Errorf("report lacks %q:\n%s", want, got.out)
		}
	}
	for _, unwanted := range []string{"00008", "Task 2.2", "Owner question", "origin/F44:"} {
		if strings.Contains(got.out, unwanted) {
			t.Errorf("report names %q:\n%s", unwanted, got.out)
		}
	}
}

// Green: once this tree holds the line's copy, nothing is printed.
func TestAgreeingLinesAreSilent(t *testing.T) {
	root, git := fixture(t)
	tip := buildOnLine(t, root, git, "F44-arm")
	git("merge", "-q", "--ff-only", tip)
	if got := run(t, root); got.code != ExitOK || got.out != "" || got.errOut != "" {
		t.Fatalf("%+v", got)
	}
}

// The work tree is what is read: an uncommitted tick and entry count as this tree's.
func TestTheWorkTreeIsTheLocalCopy(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F44-arm")
	write(t, root, planDir+"/PLAN.md", planTicked)
	write(t, root, planDir+"/JOURNAL/2026-12-02/090000Z-action-bbbbbb.md", "entry two\n")
	if got := run(t, root); got.code != ExitOK || got.out != "" {
		t.Fatalf("%+v", got)
	}
}

// ci/* branches and branches merged into the default line are not long-lived lines.
func TestCIAndMergedBranchesAreNotLines(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "ci/topic")
	tip := buildOnLine(t, root, git, "done-work")
	git("update-ref", "refs/remotes/origin/F44", tip)
	got := run(t, root)
	if got.code != ExitDrift || strings.Contains(got.out, "ci/topic") ||
		strings.Contains(got.out, "done-work") || !strings.Contains(got.out, "origin/F44:") {
		t.Fatalf("%+v", got)
	}
}

// A plan moved to Completed/ on the other line is still the same plan.
func TestAPlanMovedToCompletedIsTheSamePlan(t *testing.T) {
	root, git := fixture(t)
	git("checkout", "-q", "-b", "mover")
	if err := os.MkdirAll(filepath.Join(root, "CLAUDE/Plan/Completed"), 0o750); err != nil {
		t.Fatal(err)
	}
	git("mv", planDir, "CLAUDE/Plan/Completed/00007-thing")
	write(t, root, "CLAUDE/Plan/Completed/00007-thing/JOURNAL/2026-12-02/090000Z-action-cccccc.md", "done\n")
	git("add", "-A")
	git("commit", "-q", "-m", "complete")
	git("update-ref", "refs/remotes/origin/lightning", "HEAD")
	git("checkout", "-q", "work")
	got := run(t, root)
	if got.code != ExitDrift || !strings.Contains(got.out, "origin/lightning") || !strings.Contains(got.out, "090000Z-action-cccccc.md") {
		t.Fatalf("%+v", got)
	}
}

// --line replaces the default list; a line that does not resolve is a failure, not a pass.
func TestExplicitLines(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F44-arm")
	if got := run(t, root, "--line", "origin/F44"); got.code != ExitOK || got.out != "" {
		t.Fatalf("only origin/F44: %+v", got)
	}
	if got := run(t, root, "--line", "origin/F44-arm"); got.code != ExitDrift || !strings.Contains(got.out, "origin/F44-arm") {
		t.Fatalf("origin/F44-arm: %+v", got)
	}
	if got := run(t, root, "--line", "origin/nope"); got.code != ExitCannotRun || !strings.Contains(got.errOut, "origin/nope") {
		t.Fatalf("missing line: %+v", got)
	}
}

// A git that cannot answer stops the run loudly: the detector would otherwise certify nothing.
func TestGitErrorsAreLoud(t *testing.T) {
	root, git := fixture(t)
	git("symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
	if got := run(t, root); got.code != ExitCannotRun || got.out != "" || !strings.Contains(got.errOut, "origin/HEAD") {
		t.Fatalf("no origin/HEAD: %+v", got)
	}
	if got := run(t, t.TempDir()); got.code != ExitCannotRun || !strings.Contains(got.errOut, "ERROR") {
		t.Fatalf("not a repository: %+v", got)
	}
}

// An answer git gives that cannot be read is a failure too: each one ends the run with exit 2.
func TestUnreadableGitAnswersAreLoud(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F44-arm")
	for verb, answer := range map[string]string{
		"ls-tree":      "garbage with no tab\x00",
		"cat-file":     "deadbeef missing\n",
		"for-each-ref": "",
	} {
		var out, errOut bytes.Buffer
		lying := func(dir, stdin string, args ...string) (string, error) {
			if args[0] == verb {
				if verb == "for-each-ref" {
					return "", errors.New("for-each-ref broke")
				}
				return answer, nil
			}
			return testGit(dir, stdin, args...)
		}
		code := Main(nil, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Git: lying})
		if code != ExitCannotRun || out.Len() != 0 || !strings.Contains(errOut.String(), "could not be checked") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", verb, code, out.String(), errOut.String())
		}
	}
}

// --scripts names the root by its scripts directory, as the wrapper passes it.
func TestScriptsDirectoryNamesTheRoot(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F44-arm")
	if got := run(t, t.TempDir(), "--scripts", filepath.Join(root, "scripts")); got.code != ExitDrift {
		t.Fatalf("%+v", got)
	}
}

// Arguments are read before git is asked anything, so no repository is needed here.
func TestUsage(t *testing.T) {
	dir := t.TempDir()
	if got := run(t, dir, "--help"); got.code != ExitOK || !strings.Contains(got.out, "usage: plan-drift") {
		t.Fatalf("--help: %+v", got)
	}
	if got := run(t, dir, "--nope"); got.code != ExitCannotRun || !strings.Contains(got.errOut, "--nope") {
		t.Fatalf("--nope: %+v", got)
	}
	if got := run(t, dir, "--line"); got.code != ExitCannotRun {
		t.Fatalf("--line with no value: %+v", got)
	}
}

func TestTaskKeys(t *testing.T) {
	cases := map[string]struct {
		key    string
		ticked bool
		ok     bool
	}{
		"- [x] ✅ **Task A.1**: text":          {"Task A.1", true, true},
		"  - [ ] ⬜ `transcript.For` reads it": {"`transcript.For` reads it", false, true},
		"* [X] 🔄 **Task 3**":                  {"Task 3", true, true},
		"- [ ] <!-- placeholder -->":          {"<!-- placeholder -->", false, true},
		"plain prose":                         {"", false, false},
		"- [~] odd marker":                    {"", false, false},
	}
	for line, want := range cases {
		key, ticked, ok := taskOf(line)
		if key != want.key || ticked != want.ticked || ok != want.ok {
			t.Errorf("%q: got (%q, %v, %v), want %+v", line, key, ticked, ok, want)
		}
	}
}
