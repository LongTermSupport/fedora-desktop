package plandrift

import (
	"bytes"
	"errors"
	"fmt"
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
	// The fixtures set origin's refs by hand; fetching is tested on its own below.
	code := Main(append([]string{"--no-fetch"}, args...), env)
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
	buildOnLine(t, root, git, "F43")
	got := run(t, root)
	if got.code != ExitDrift {
		t.Fatalf("%+v", got)
	}
	for _, want := range []string{
		"git show origin/F43:CLAUDE/Plan/00007-thing/PLAN.md",
		"1 new journal entry",
		"ticked there, open here: Task 2.1; an unlabelled task",
		"newest there 2026-12-02 09:00Z, here 2026-12-01 10:00Z",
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
	tip := buildOnLine(t, root, git, "F43")
	git("merge", "-q", "--ff-only", tip)
	if got := run(t, root); got.code != ExitOK || got.out != "" || !strings.Contains(got.errOut, "PLAN-DRIFT-OK: 2 plan(s) compared with 2 line(s)") {
		t.Fatalf("%+v", got)
	}
}

// commitOnLine commits the given files on a side branch from the work tree's HEAD, points
// refs/remotes/origin/<line> at it, and returns the work tree to HEAD.
func commitOnLine(t *testing.T, root string, git func(...string) string, line string, files map[string]string) {
	t.Helper()
	git("checkout", "-q", "-b", "side-"+line)
	for rel, body := range files {
		write(t, root, rel, body)
	}
	git("add", "-A")
	git("commit", "-q", "--allow-empty", "-m", "on "+line)
	git("update-ref", "refs/remotes/origin/"+line, "HEAD")
	git("checkout", "-q", "work")
}

// A line that only holds the older copy is not ahead: a task re-opened here, or a journal file
// removed here, after the lines split, is this tree's change, not the line's.
func TestAnOlderCopyIsNotAhead(t *testing.T) {
	root, git := fixture(t)
	write(t, root, planDir+"/PLAN.md", planTicked)
	git("add", "-A")
	git("commit", "-q", "-m", "tick")
	git("update-ref", "refs/remotes/origin/F44", "HEAD")
	commitOnLine(t, root, git, "older", nil)
	write(t, root, planDir+"/PLAN.md", planOpen)
	git("rm", "-q", planDir+"/JOURNAL/2026-12-01/100000Z-action-aaaaaa.md")
	git("commit", "-q", "-am", "re-open")
	if got := run(t, root, "--line", "origin/older"); got.code != ExitOK || got.out != "" {
		t.Fatalf("%+v", got)
	}
}

// An entry appended to an old-style day file on the line is a journal change there.
func TestADayFileAppendedOnTheLineIsReported(t *testing.T) {
	root, git := fixture(t)
	day := planDir + "/JOURNAL/2026-11-30.md"
	write(t, root, day, "first\n")
	git("add", "-A")
	git("commit", "-q", "-m", "day file")
	commitOnLine(t, root, git, "appender", map[string]string{day: "first\nsecond\n"})
	got := run(t, root, "--line", "origin/appender")
	if got.code != ExitDrift || !strings.Contains(got.out, "1 journal file changed there (JOURNAL/2026-11-30.md)") {
		t.Fatalf("%+v", got)
	}
}

// A line that holds a plan both active and under Completed/ is read from the copy whose PLAN.md
// it shows, so the read-it line names the copy the ticks came from.
func TestTheReadLineNamesTheCopyTheTicksCameFrom(t *testing.T) {
	root, git := fixture(t)
	commitOnLine(t, root, git, "both", map[string]string{
		"CLAUDE/Plan/Completed/00007-thing/PLAN.md": planTicked,
	})
	got := run(t, root, "--line", "origin/both")
	if got.code != ExitDrift || !strings.Contains(got.out, "git show origin/both:CLAUDE/Plan/Completed/00007-thing/PLAN.md") {
		t.Fatalf("%+v", got)
	}
}

// A checkbox inside a fenced code block is an example, not a task, and does not make a real
// task's key ambiguous.
func TestCheckboxesInCodeBlocksAreNotTasks(t *testing.T) {
	root, git := fixture(t)
	example := "\n```markdown\n- [ ] ⬜ **Task 2.1**: an example\n```\n"
	write(t, root, planDir+"/PLAN.md", planOpen+example)
	git("commit", "-q", "-am", "example")
	commitOnLine(t, root, git, "ticker", map[string]string{planDir + "/PLAN.md": planTicked + example})
	got := run(t, root, "--line", "origin/ticker")
	if got.code != ExitDrift || !strings.Contains(got.out, "open here: Task 2.1") {
		t.Fatalf("%+v", got)
	}
}

// A plan only the line has is not drift; a line named twice is compared once.
func TestAPlanOnOneSideOnlyAndARepeatedLine(t *testing.T) {
	root, git := fixture(t)
	commitOnLine(t, root, git, "newplan", map[string]string{"CLAUDE/Plan/00009-new/JOURNAL/2026-12-02/x.md": "x\n"})
	if got := run(t, root, "--line", "origin/newplan"); got.code != ExitOK || got.out != "" {
		t.Fatalf("one side only: %+v", got)
	}
	buildOnLine(t, root, git, "F43")
	got := run(t, root, "--line", "origin/F43", "--line", "origin/F43")
	if got.code != ExitDrift || strings.Count(got.out, "00007-thing") != 1 {
		t.Fatalf("repeated line: %+v", got)
	}
}

// A tree with no plans, or a dangling origin/HEAD, could not compare anything: exit 2.
func TestNothingToCompareIsNotAPass(t *testing.T) {
	root, git := fixture(t)
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
	if got := run(t, root); got.code != ExitCannotRun || !strings.Contains(got.errOut, "refs/remotes/origin/gone") {
		t.Fatalf("dangling origin/HEAD: %+v", got)
	}
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/F44")
	if err := os.RemoveAll(filepath.Join(root, "CLAUDE")); err != nil {
		t.Fatal(err)
	}
	if got := run(t, root); got.code != ExitCannotRun || !strings.Contains(got.errOut, "no plan") {
		t.Fatalf("no plans: %+v", got)
	}
}

// The work tree is what is read: an uncommitted tick and entry count as this tree's.
func TestTheWorkTreeIsTheLocalCopy(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F43")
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
	if got.code != ExitDrift || !strings.Contains(got.out, "origin/lightning") || !strings.Contains(got.out, "there 2026-12-02 09:00Z") {
		t.Fatalf("%+v", got)
	}
}

// --line replaces the default list; a line that does not resolve is a failure, not a pass.
func TestExplicitLines(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F43")
	if got := run(t, root, "--line", "origin/F44"); got.code != ExitOK || got.out != "" {
		t.Fatalf("only origin/F44: %+v", got)
	}
	if got := run(t, root, "--line", "origin/F43"); got.code != ExitDrift || !strings.Contains(got.out, "origin/F43") {
		t.Fatalf("origin/F43: %+v", got)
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

// A git that fails to resolve origin/HEAD's target is said as a failure with its cause, never as
// a branch that does not exist (project_error_folded_to_absence).
func TestAFailedResolveOfTheDefaultIsNotAbsence(t *testing.T) {
	root, git := fixture(t)
	if def := strings.TrimSpace(git("symbolic-ref", "refs/remotes/origin/HEAD")); def != "refs/remotes/origin/F44" {
		t.Fatalf("fixture's origin/HEAD is %q", def)
	}
	var out, errOut bytes.Buffer
	failing := func(dir, stdin string, args ...string) (string, error) {
		if args[0] == "rev-parse" {
			return "", errors.New("git rev-parse exited 128: fatal: object store unreadable")
		}
		return testGit(dir, stdin, args...)
	}
	code := Main([]string{"--no-fetch"}, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Git: failing})
	msg := errOut.String()
	if code != ExitCannotRun || strings.Contains(msg, "does not exist") || !strings.Contains(msg, "object store unreadable") {
		t.Fatalf("exit %d, stderr %q", code, msg)
	}
}

// An answer git gives that cannot be read is a failure too: each one ends the run with exit 2.
func TestUnreadableGitAnswersAreLoud(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F43")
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
		code := Main([]string{"--no-fetch"}, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Git: lying})
		if code != ExitCannotRun || out.Len() != 0 || !strings.Contains(errOut.String(), "could not be checked") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", verb, code, out.String(), errOut.String())
		}
	}
}

// --scripts names the root by its scripts directory, as the wrapper passes it.
func TestScriptsDirectoryNamesTheRoot(t *testing.T) {
	root, git := fixture(t)
	buildOnLine(t, root, git, "F43")
	if got := run(t, t.TempDir(), "--scripts", filepath.Join(root, "scripts")); got.code != ExitDrift {
		t.Fatalf("%+v", got)
	}
}

// runFetching runs the command as a coordinator does: fetching origin first.
func runFetching(t *testing.T, root string) outcome {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Main(nil, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Git: testGit})
	return outcome{code, out.String(), errOut.String()}
}

// The lines are fetched before they are compared: a line pushed to origin since the last fetch
// is seen.
func TestTheLinesAreFetchedFirst(t *testing.T) {
	root, git := fixture(t)
	origin := t.TempDir()
	git("init", "-q", "--bare", origin)
	git("remote", "add", "origin", origin)
	git("push", "-q", "origin", "work:refs/heads/F44")
	tip := buildOnLine(t, root, git, "F43")
	git("push", "-q", "origin", tip+":refs/heads/F43")
	git("update-ref", "-d", "refs/remotes/origin/F43")
	got := runFetching(t, root)
	if got.code != ExitDrift || !strings.Contains(got.out, "origin/F43") {
		t.Fatalf("%+v", got)
	}
}

// A fetch that fails is said plainly, and the verdict is "unknown" (exit 2), never "no drift".
func TestAFailedFetchIsDriftUnknown(t *testing.T) {
	root, git := fixture(t)
	git("remote", "add", "origin", filepath.Join(t.TempDir(), "no-such-repository"))
	got := runFetching(t, root)
	if got.code != ExitCannotRun || got.out != "" || !strings.Contains(got.errOut, "could not fetch origin, so drift is unknown") {
		t.Fatalf("%+v", got)
	}
}

// manyBranches is the session-start incident: the default line moved on 12 plans, and 12 work
// branches built on it carry exactly its entries. It returns the root.
func manyBranches(t *testing.T) string {
	t.Helper()
	root, git := fixture(t)
	plans := make([]string, 12)
	for i := range plans {
		// Names as long as the repository's own, so the size bound is not met by short names.
		plans[i] = fmt.Sprintf("CLAUDE/Plan/%05d-a-plan-named-like-real-ones-%02d", 10+i, i)
		write(t, root, plans[i]+"/PLAN.md", planOpen)
		write(t, root, plans[i]+"/JOURNAL/2026-12-01/100000Z-action-aaaaaa.md", "one\n")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "plans")
	git("checkout", "-q", "-b", "default")
	for _, p := range plans {
		write(t, root, p+"/JOURNAL/2026-12-05/120000Z-action-bbbbbb.md", "two\n")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "default moves on")
	git("update-ref", "refs/remotes/origin/F44", "HEAD")
	for i := range 12 {
		git("commit", "-q", "--allow-empty", "-m", fmt.Sprintf("work %d", i))
		git("update-ref", fmt.Sprintf("refs/remotes/origin/work-%02d", i), "HEAD")
		git("reset", "-q", "--soft", "refs/remotes/origin/F44")
	}
	git("checkout", "-q", "work")
	return root
}

// Unbounded advice at session start, red: one block per (plan, branch) made 137 blocks and 51 KB.
// The report is one entry per plan, capped at maxPlans, with the command that lists the rest.
func TestManyBranchesAreOneEntryPerPlanAndCapped(t *testing.T) {
	root := manyBranches(t)
	got := run(t, root)
	t.Logf("report: %d bytes", len(got.out))
	if got.code != ExitDrift {
		t.Fatalf("%+v", got)
	}
	if len(got.out) >= 2048 {
		t.Errorf("report is %d bytes, want under 2048:\n%s", len(got.out), got.out)
	}
	if n := strings.Count(got.out, "  git show "); n != maxPlans {
		t.Errorf("%d entries, want %d:\n%s", n, maxPlans, got.out)
	}
	for _, want := range []string{
		"git show origin/F44:CLAUDE/Plan/00010-a-plan-named-like-real-ones-00/PLAN.md", "and 12 other branches",
		"and 2 more plans: ./scripts/plan-drift.bash --all",
	} {
		if !strings.Contains(got.out, want) {
			t.Errorf("report lacks %q:\n%s", want, got.out)
		}
	}
	if strings.Contains(got.out, "origin/work-") {
		t.Errorf("a branch that only carries the default line is named:\n%s", got.out)
	}
	all := run(t, root, "--all")
	if n := strings.Count(all.out, "  git show "); all.code != ExitDrift || n != 12 || strings.Contains(all.out, "more plans") {
		t.Errorf("--all: %d entries:\n%s", n, all.out)
	}
}

// A branch with newer entries than the default line is the one named, and the default line is
// counted with the others.
func TestTheBranchWithTheNewestEntryIsNamed(t *testing.T) {
	root, git := fixture(t)
	commitOnLine(t, root, git, "older", map[string]string{planDir + "/JOURNAL/2026-12-02/080000Z-a-cccccc.md": "x\n"})
	buildOnLine(t, root, git, "newer")
	got := run(t, root, "--line", "origin/older", "--line", "origin/newer")
	if got.code != ExitDrift || !strings.Contains(got.out, "git show origin/newer:") ||
		!strings.Contains(got.out, "; and 1 other branch\n") || strings.Count(got.out, "  git show ") != 1 {
		t.Fatalf("%+v", got)
	}
}

// A long list of ticked tasks or changed files is cut, so one entry stays one short line.
func TestListsInAnEntryAreBounded(t *testing.T) {
	if got := listed([]string{"a", "b", "c", "d", "e"}, "; "); got != "a; b; c; and 2 more" {
		t.Fatalf("%q", got)
	}
	if got := listed([]string{"a", "b"}, ", "); got != "a, b" {
		t.Fatalf("%q", got)
	}
}

func TestEntryTimes(t *testing.T) {
	for p, want := range map[string]string{
		"JOURNAL/2026-12-03/114929Z-action-9fe81b.md": "2026-12-03 11:49:29Z",
		"JOURNAL/2026-11-30.md":                       "2026-11-30",
		"JOURNAL/notes.md":                            "",
	} {
		if got := entryTime(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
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
