package plancoherence

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type world struct {
	mem      fstest.MapFS
	out, err strings.Builder
}

func newWorld(files map[string]string) *world {
	w := &world{mem: fstest.MapFS{}}
	for p, text := range files {
		w.mem[p] = &fstest.MapFile{Data: []byte(text)}
	}
	return w
}

func (w *world) run(args ...string) ExitCode {
	return Main(args, Env{
		Stdout:  &w.out,
		Stderr:  &w.err,
		Cwd:     "/repo",
		Resolve: func(p string) (string, error) { return p, nil },
		Open:    func(string) fs.FS { return w.mem },
	})
}

const (
	goodPlan = "- [x] ✅ **Task 1.1**: done\n- [ ] ⬜ **Task 1.2**: to do\n"
	badPlan  = "- [x] ✅ **Task 1.1**: done\n  - [ ] ⬜ leftover\n"
)

func TestACleanTreeIsOKAndCountsPlans(t *testing.T) {
	w := newWorld(map[string]string{
		"CLAUDE/Plan/00001-x/PLAN.md":           goodPlan,
		"CLAUDE/Plan/Completed/00002-y/PLAN.md": goodPlan,
	})
	if got := w.run(); got != ExitOK {
		t.Fatalf("exit %d: %s", got, w.err.String())
	}
	if !strings.Contains(w.out.String(), "PLAN-COHERENCE-OK: 2 PLAN.md file(s)") {
		t.Errorf("stdout: %q", w.out.String())
	}
}

func TestAnIncoherentPlanFailsAndNamesFileLineAndFix(t *testing.T) {
	w := newWorld(map[string]string{
		"CLAUDE/Plan/00001-x/PLAN.md":           goodPlan,
		"CLAUDE/Plan/Completed/00002-y/PLAN.md": badPlan,
	})
	if got := w.run(); got != ExitFailed {
		t.Fatalf("exit %d", got)
	}
	for _, want := range []string{"CLAUDE/Plan/Completed/00002-y/PLAN.md:1:", "line 2", "Fix:", "1 plan coherence finding(s) across 2"} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("%q not in:\n%s", want, w.err.String())
		}
	}
	if strings.Contains(w.err.String(), "00001-x") {
		t.Errorf("the coherent plan is named:\n%s", w.err.String())
	}
}

func TestNoPlanFoundIsCannotRunNotClean(t *testing.T) {
	w := newWorld(map[string]string{"CLAUDE/Plan/00001-x/README.md": "x"})
	if got := w.run(); got != ExitCannotRun {
		t.Fatalf("exit %d", got)
	}
	if !strings.Contains(w.err.String(), "certified nothing") {
		t.Errorf("stderr: %q", w.err.String())
	}
}

func TestAMissingPlanRootIsCannotRun(t *testing.T) {
	if got := newWorld(map[string]string{}).run(); got != ExitCannotRun {
		t.Fatalf("exit %d", got)
	}
}

func TestHelpAndUnknownArguments(t *testing.T) {
	w := newWorld(nil)
	if got := w.run("--help"); got != ExitOK || !strings.Contains(w.out.String(), "usage:") {
		t.Fatalf("help: exit %d, %q", got, w.out.String())
	}
	w = newWorld(nil)
	if got := w.run("--nope"); got != ExitCannotRun || !strings.Contains(w.err.String(), "unknown argument") {
		t.Fatalf("unknown: exit %d, %q", got, w.err.String())
	}
}

func TestACancelledPlanIsNotJudged(t *testing.T) {
	w := newWorld(map[string]string{
		"CLAUDE/Plan/00001-x/PLAN.md":           goodPlan,
		"CLAUDE/Plan/Cancelled/00002-y/PLAN.md": badPlan,
	})
	if got := w.run(); got != ExitOK {
		t.Fatalf("exit %d: %s", got, w.err.String())
	}
}
