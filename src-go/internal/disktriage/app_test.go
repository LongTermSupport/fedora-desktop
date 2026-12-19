package disktriage

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

type rig struct {
	app         App
	out, errOut *bytes.Buffer
}

func appOver(g Git, disk Disk) rig {
	r := rig{out: &bytes.Buffer{}, errOut: &bytes.Buffer{}}
	r.app = App{
		Git:    g,
		Disk:   disk,
		Stdout: r.out,
		Stderr: r.errOut,
		Getwd:  func() (string, error) { return "/r", nil },
	}
	return r
}

func TestTheReportListsEveryWorktreeAndChangesNothing(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	code := r.app.Run(context.Background(), nil)
	if code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, r.errOut)
	}
	for _, want := range []string{
		"reclaim: git -C /r worktree remove /r/clean",
		"kept: /r/dirty (uncommitted changes)",
		"kept: /r/keepsake",
	} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, r.out)
		}
	}
	if len(g.removed) != 0 {
		t.Fatalf("a report removed %v", g.removed)
	}
}

func TestReclaimWithoutApplyIsADryRun(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	code := r.app.Run(context.Background(), []string{"reclaim"})
	if code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, r.errOut)
	}
	if len(g.removed) != 0 {
		t.Fatalf("a dry run removed %v", g.removed)
	}
	if !strings.Contains(r.out.String(), "would run: git -C /r worktree remove /r/clean") {
		t.Errorf("dry run does not name the command:\n%s", r.out)
	}
}

func TestReclaimApplyRemovesOnlyTheProvenSafeOnes(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	code := r.app.Run(context.Background(), []string{"reclaim", "--apply"})
	if code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, r.errOut)
	}
	want := "/r/clean,/r/built"
	if got := strings.Join(g.removed, ","); got != want {
		t.Fatalf("removed %s, want %s", got, want)
	}
}

func TestAFailedRemovalIsReportedAndFailsTheRun(t *testing.T) {
	g, disk := world()
	g.removeBy = map[string]error{"/r/clean": errors.New("the worktree has changes")}
	r := appOver(g, disk)
	code := r.app.Run(context.Background(), []string{"reclaim", "--apply"})
	if code != term.ExitFailure {
		t.Fatalf("exit %d, want failure", code)
	}
	if !strings.Contains(r.errOut.String(), "the worktree has changes") {
		t.Errorf("stderr lacks the refusal: %s", r.errOut)
	}
	if got := strings.Join(g.removed, ","); got != "/r/built" {
		t.Errorf("the rest was not carried on with: %s", got)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{"--frobnicate"}, {"--apply"}, {"--repo"}, {"--repo", ""}} {
		g, disk := world()
		r := appOver(g, disk)
		if code := r.app.Run(context.Background(), args); code != term.ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr %s", args, code, r.errOut)
		}
	}
}

func TestHelpIsOnStdout(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	if code := r.app.Run(context.Background(), []string{"--help"}); code != term.ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.out.String(), "Usage: disk-triage") {
		t.Errorf("help: %s", r.out)
	}
}

func TestReclaimAnswersHelpToo(t *testing.T) {
	g, disk := world()
	for _, verb := range HelpVerbs() {
		r := appOver(g, disk)
		if code := r.app.Run(context.Background(), append(verb, "--help")); code != term.ExitOK {
			t.Fatalf("%v --help: exit %d", verb, code)
		}
		if !strings.Contains(r.out.String(), "Usage: disk-triage") {
			t.Errorf("%v --help: %s", verb, r.out)
		}
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("write: broken pipe") }

func TestAReportThatCannotBeWrittenFailsTheRun(t *testing.T) {
	for _, args := range [][]string{nil, {"reclaim"}, {"--help"}} {
		g, disk := world()
		r := appOver(g, disk)
		r.app.Stdout = brokenWriter{}
		code := r.app.Run(context.Background(), args)
		if code != term.ExitFailure {
			t.Errorf("args %v: exit %d with an unwritable stdout, want failure", args, code)
		}
		if !strings.Contains(r.errOut.String(), "broken pipe") {
			t.Errorf("args %v: stderr does not name the write error: %q", args, r.errOut)
		}
	}
}

func TestAnUnwritableReportStillRemovesNothingWithoutApply(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	r.app.Stdout = brokenWriter{}
	r.app.Run(context.Background(), []string{"reclaim"})
	if len(g.removed) != 0 {
		t.Fatalf("a dry run removed %v", g.removed)
	}
}

// afterWrites accepts its first n writes and refuses every one after.
type afterWrites struct{ n int }

func (a *afterWrites) Write(p []byte) (int, error) {
	if a.n == 0 {
		return 0, errors.New("write: no space left on device")
	}
	a.n--
	return len(p), nil
}

func TestApplyOnAnUnwritableReportRemovesNothing(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	r.app.Stdout = brokenWriter{}
	code := r.app.Run(context.Background(), []string{"reclaim", "--apply"})
	if code != term.ExitFailure {
		t.Fatalf("exit %d, want failure", code)
	}
	if len(g.removed) != 0 {
		t.Fatalf("removed %v with no way to report it", g.removed)
	}
	if !strings.Contains(r.errOut.String(), "after 0 removals") {
		t.Errorf("stderr does not count the removals: %q", r.errOut)
	}
}

func TestApplyStopsAtTheFirstReportWriteError(t *testing.T) {
	g, disk := world()
	r := appOver(g, disk)
	r.app.Stdout = &afterWrites{n: 1}
	code := r.app.Run(context.Background(), []string{"reclaim", "--apply"})
	if code != term.ExitFailure {
		t.Fatalf("exit %d, want failure", code)
	}
	if got := strings.Join(g.removed, ","); got != "/r/clean" {
		t.Fatalf("removed %q, want only the one whose report line was lost", got)
	}
	for _, want := range []string{"no space left on device", "after 1 removal"} {
		if !strings.Contains(r.errOut.String(), want) {
			t.Errorf("stderr lacks %q: %q", want, r.errOut)
		}
	}
}

func TestAnUnwritableStderrDoesNotMaskTheFailureCode(t *testing.T) {
	g, disk := world()
	g.baseErr = errors.New("ref does not resolve")
	r := appOver(g, disk)
	r.app.Stderr = brokenWriter{}
	if code := r.app.Run(context.Background(), nil); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
}

func TestAnUnresolvableBaseFailsTheRun(t *testing.T) {
	g, disk := world()
	g.baseErr = errors.New("ref does not resolve")
	r := appOver(g, disk)
	if code := r.app.Run(context.Background(), nil); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(r.errOut.String(), "ref does not resolve") {
		t.Errorf("stderr: %s", r.errOut)
	}
}
