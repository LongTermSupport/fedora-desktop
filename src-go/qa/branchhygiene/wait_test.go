package branchhygiene

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// landingWorld is a run whose clock moves only while it sleeps, over an origin that a fetch may
// change.
type landingWorld struct {
	git       *fakeGit
	clock     time.Time
	fetches   int
	fetchCode int
	// afterFetch changes origin when the fetch of that number is made.
	afterFetch map[int]func(*fakeGit)
}

func (w *landingWorld) Run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	if strings.Join(c.Argv, " ") != "git fetch --prune --quiet origin" {
		return w.git.Run(ctx, c)
	}
	w.fetches++
	if change := w.afterFetch[w.fetches]; change != nil {
		change(w.git)
	}
	return proc.Result{Code: w.fetchCode, Stderr: "no route"}, nil
}

func (w *landingWorld) judge(event, ref string) outcome {
	var out, errOut bytes.Buffer
	w.clock = now
	vars := map[string]string{"GITHUB_EVENT_NAME": event, "GITHUB_REF": ref}
	code := Main(nil, Env{
		Stdout: &out, Stderr: &errOut, Cwd: "/repo",
		Eval:     func(p string) (string, error) { return p, nil },
		Now:      func() time.Time { return w.clock },
		Sleep:    func(d time.Duration) { w.clock = w.clock.Add(d) },
		Git:      w,
		ReadFile: func(string) ([]byte, error) { return []byte(goodPolicy), nil },
		Getenv:   func(k string) string { return vars[k] },
	})
	return outcome{int(code), out.String(), errOut.String()}
}

func (w *landingWorld) waited() time.Duration { return w.clock.Sub(now) }

const landedRef = "refs/heads/F44"

func landed() *fakeGit {
	return &fakeGit{refs: refLine("feat/done", 1), mergedNames: map[string]bool{"feat/done": true}}
}

func TestALandingIsGreenOnceItsMergedBranchIsGone(t *testing.T) {
	w := &landingWorld{git: landed(), afterFetch: map[int]func(*fakeGit){3: func(g *fakeGit) { g.refs = "" }}}
	r := w.judge("push", landedRef)
	if r.code != 0 || w.waited() != 3*time.Minute || !strings.Contains(r.err, "feat/done") {
		t.Fatalf("waited %s: %+v", w.waited(), r)
	}
}

func TestAMergedBranchThatStaysFailsItsOwnLanding(t *testing.T) {
	w := &landingWorld{git: landed()}
	r := w.judge("push", landedRef)
	if r.code != 1 || w.waited() != CleanupWait || !strings.Contains(r.out, "MERGED-NOT-DELETED") {
		t.Fatalf("waited %s: %+v", w.waited(), r)
	}
}

// What the wait does not wait for is judged at once, with the same verdict as on any other run.
func TestALandingWaitsForNothingElse(t *testing.T) {
	for name, c := range map[string]struct {
		git  *fakeGit
		code int
		want string
	}{
		"dormant":              {&fakeGit{refs: refLine("feat/old", 9)}, 1, "DORMANT-FAIL"},
		"over the cap":         {&fakeGit{refs: refLine("a", 1) + refLine("b", 1)}, 1, "OVER-CAP"},
		"merged, but exempt":   {&fakeGit{refs: refLine("F44", 1), mergedNames: map[string]bool{"F44": true}}, 0, "0 open"},
		"nothing to clean up":  {&fakeGit{refs: refLine("feat/a", 1)}, 0, "1 open"},
		"no branches whatever": {&fakeGit{}, 0, "0 open"},
	} {
		w := &landingWorld{git: c.git}
		if r := w.judge("push", landedRef); r.code != c.code || w.waited() != 0 || !strings.Contains(r.out, c.want) {
			t.Errorf("%s: waited %s: %+v", name, w.waited(), r)
		}
	}
}

func TestAnyOtherRunJudgesAMergedBranchAtOnce(t *testing.T) {
	for _, c := range [][2]string{
		{"schedule", landedRef},
		{"workflow_dispatch", landedRef},
		{"push", "refs/heads/F43"},
		{"push", ""},
		{"", landedRef},
		{"", ""},
		{"PUSH", landedRef},
	} {
		w := &landingWorld{git: landed()}
		if r := w.judge(c[0], c[1]); r.code != 1 || w.waited() != 0 || w.fetches != 0 {
			t.Errorf("%q: waited %s, %d fetches: %+v", c, w.waited(), w.fetches, r)
		}
	}
}

// What appears during the wait is judged with the rest: the last look is the whole judgement.
func TestTheLastLookIsJudgedWhole(t *testing.T) {
	w := &landingWorld{git: landed(), afterFetch: map[int]func(*fakeGit){1: func(g *fakeGit) { g.refs = refLine("feat/old", 9) }}}
	if r := w.judge("push", landedRef); r.code != 1 || !strings.Contains(r.out, "DORMANT-FAIL") || strings.Contains(r.out, "MERGED") {
		t.Fatalf("%+v", r)
	}
}

func TestAFetchThatFailsInTheWaitIsNoVerdict(t *testing.T) {
	refused := &landingWorld{git: landed(), fetchCode: 128}
	if r := refused.judge("push", landedRef); r.code != 2 || !strings.Contains(r.err, "git fetch exited 128: no route") {
		t.Errorf("refused: %+v", r)
	}
	broken := &landingWorld{git: landed(), afterFetch: map[int]func(*fakeGit){1: func(g *fakeGit) { g.err = errors.New("no git") }}}
	if r := broken.judge("push", landedRef); r.code != 2 || !strings.Contains(r.err, "no git") {
		t.Errorf("broken: %+v", r)
	}
}
