package ciscope

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

const (
	cwd    = "/repo"
	f44Tip = "4444444444444444444444444444444444444444"
	f43Tip = "3333333333333333333333333333333333333333"
	f45Tip = "5555555555555555555555555555555555555555"
	policy = "cap = 10\nwarn_days = 3\nfail_days = 7\nexempt = [\"F44\", \"F42\", \"F43\", \"F45\"]\n"
)

// lineTips is the remote's protected lines; F42 is absent from origin.
var lineTips = map[string]string{"F44": f44Tip, "F43": f43Tip, "F45": f45Tip}

// before is the head of a protected line before a push.
const before = "6666666666666666666666666666666666666666"

// fake is git over a remote with lineTips and a HEAD containing the tips in contains; commits are
// the other commits the checkout has. A command it was not told about fails the test.
type fake struct {
	t        *testing.T
	tips     map[string]string
	contains map[string]bool
	commits  map[string]bool
	broken   string
	ran      []string
}

func newFake(t *testing.T, contains ...string) *fake {
	t.Helper()
	f := &fake{t: t, tips: maps.Clone(lineTips), contains: map[string]bool{before: true}, commits: map[string]bool{before: true}}
	for _, c := range contains {
		f.contains[f.tips[c]] = true
	}
	return f
}

// commitAnswer is git rev-parse --verify --quiet <sha>^{commit} over the commits the checkout has.
func (f *fake) commitAnswer(key string) (proc.Result, bool) {
	ref, ok := strings.CutPrefix(key, "git rev-parse --verify --quiet ")
	if !ok || strings.HasPrefix(ref, "refs/") {
		return proc.Result{}, false
	}
	sha := strings.TrimSuffix(ref, "^{commit}")
	if f.commits[sha] {
		return proc.Result{Stdout: sha + "\n"}, true
	}
	return proc.Result{Code: 1}, true
}

func (f *fake) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	key := strings.Join(c.Argv, " ")
	if key == "git rev-parse --show-toplevel" && c.Dir == cwd {
		return proc.Result{Stdout: cwd + "\n"}, nil
	}
	f.ran = append(f.ran, key)
	if c.Dir != cwd {
		f.t.Errorf("%q run in %q, not the checkout", key, c.Dir)
	}
	if f.broken != "" && strings.Contains(key, f.broken) {
		return proc.Result{Code: 128, Stderr: "fatal: broken"}, nil
	}
	if res, ok := f.commitAnswer(key); ok {
		return res, nil
	}
	if ref, ok := strings.CutPrefix(key, "git rev-parse --verify --quiet refs/remotes/origin/"); ok {
		name := strings.TrimSuffix(ref, "^{commit}")
		if sha, found := f.tips[name]; found {
			return proc.Result{Stdout: sha + "\n"}, nil
		}
		return proc.Result{Code: 1}, nil
	}
	if sha, ok := strings.CutPrefix(key, "git merge-base --is-ancestor "); ok {
		if f.contains[strings.TrimSuffix(sha, " HEAD")] {
			return proc.Result{}, nil
		}
		return proc.Result{Code: 1}, nil
	}
	f.t.Errorf("unexpected command %q", key)
	return proc.Result{Code: 2, Stderr: "unexpected"}, nil
}

type rig struct {
	git      *fake
	out, err bytes.Buffer
	policy   string
}

func (r *rig) readFile(path string) ([]byte, error) {
	content := map[string]string{
		filepath.Join(cwd, branchhygiene.PolicyFile): r.policy,
	}
	text, known := content[path]
	switch {
	case !known:
		return nil, errors.New("no such file " + path)
	case text == "":
		return nil, os.ErrNotExist
	}
	return []byte(text), nil
}

func (r *rig) run(args ...string) ExitCode {
	return Main(context.Background(), args, Env{Stdout: &r.out, Stderr: &r.err, Runner: r.git, Cwd: cwd, ReadFile: r.readFile})
}

func newRig(t *testing.T, contains ...string) *rig {
	t.Helper()
	return &rig{git: newFake(t, contains...), policy: policy}
}

func push(ref string) []string { return []string{"--event", "push", "--ref", ref, "--default", "F44"} }

// pushFrom is a push that moved ref from the commit sha.
func pushFrom(ref, sha string) []string { return append(push(ref), "--before", sha) }

// wantScope is a decided scope: the protected line and the diff base, and no mode, which the
// scope gate (actions-qa scope) decides from the files changed since that base.
func (r *rig) wantScope(t *testing.T, code ExitCode, line, base string) {
	t.Helper()
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.err.String())
	}
	want := "line=" + line + "\nbase=" + base + "\n"
	if r.out.String() != want {
		t.Fatalf("stdout %q, want %q", r.out.String(), want)
	}
	if !strings.Contains(r.err.String(), "qa-ci-scope: ") {
		t.Errorf("no reason on stderr: %q", r.err.String())
	}
}

// C1: a release tag has no diff base (the scope gate, told no files, runs it in full), and git
// is not asked.
func TestATagHasNoDiffBase(t *testing.T) {
	r := newRig(t)
	r.wantScope(t, r.run(push("refs/tags/44.1.0")...), "", "")
	if len(r.git.ran) != 0 {
		t.Errorf("git asked %v", r.git.ran)
	}
}

// C2: a push to a protected branch is judged against the head before the push, for every line
// the policy protects: the commit was judged on its ci/ branch already.
func TestAProtectedBranchIsJudgedAgainstTheHeadBeforeThePush(t *testing.T) {
	for _, branch := range []string{"F44", "F43", "F45", "F42"} {
		r := newRig(t)
		r.wantScope(t, r.run(pushFrom("refs/heads/"+branch, before)...), branch, before)
	}
}

// C2a: a protected push whose previous head cannot be had (no --before, a new branch's zero id,
// a commit the checkout lacks, or one HEAD does not contain after a force-push) has no diff base:
// there is no range to judge, and the scope gate, told no files, runs it in full.
func TestAProtectedPushWithNoUsableHeadBeforeHasNoDiffBase(t *testing.T) {
	cases := map[string]struct {
		args    []string
		known   bool
		contain bool
	}{
		"no --before":   {args: push("refs/heads/F44")},
		"a new branch":  {args: pushFrom("refs/heads/F44", strings.Repeat("0", 40))},
		"not fetched":   {args: pushFrom("refs/heads/F44", before)},
		"a force-push":  {args: pushFrom("refs/heads/F44", before), known: true},
		"short zero id": {args: pushFrom("refs/heads/F43", "0000000")},
	}
	for name, c := range cases {
		r := newRig(t)
		r.git.commits[before] = c.known
		r.git.contains[before] = c.contain
		r.wantScope(t, r.run(c.args...), strings.TrimPrefix(c.args[3], "refs/heads/"), "")
		if slices.ContainsFunc(r.git.ran, func(k string) bool { return strings.HasPrefix(k, "git diff") }) {
			t.Errorf("%s: a range was diffed: %v", name, r.git.ran)
		}
	}
}

// C2b: a protected push is judged against the head before it whatever it changes: what judges
// everything is the scope gate's judge-change trigger (fullRun.judgePaths in
// .github/actions-qa-ci.yml), which reads the same range, so this tool reads no path list.
func TestAProtectedPushThatChangesTheJudgesStillHasItsDiffBase(t *testing.T) {
	r := newRig(t)
	r.wantScope(t, r.run(pushFrom("refs/heads/F44", before)...), "F44", before)
	if slices.ContainsFunc(r.git.ran, func(k string) bool { return strings.HasPrefix(k, "git diff") }) {
		t.Errorf("the range was read for a path list: %v", r.git.ran)
	}
}

// C13: a manual run (workflow_dispatch) has no diff base on whatever ref it was started on (the
// scope gate's manual trigger runs it in full), and git is not asked.
func TestAManualRunHasNoDiffBase(t *testing.T) {
	r := newRig(t)
	r.wantScope(t, r.run("--event", "workflow_dispatch", "--ref", "refs/heads/F44", "--default", "F44"), "", "")
	if len(r.git.ran) != 0 {
		t.Errorf("git asked %v", r.git.ran)
	}
}

// C3: a release-<version> branch, which the release workflow cuts and whose run its tag job
// reads, has no diff base (the scope gate's release-branch trigger runs it in full), and is not
// refused for the line it lacks.
func TestAReleaseBranchHasNoDiffBase(t *testing.T) {
	r := newRig(t)
	r.wantScope(t, r.run(push("refs/heads/release-44.2.0")...), "", "")
}

// C4: a work branch that contains the default branch's tip is judged against it,
// even when it contains another line too.
func TestAWorkBranchOnTheDefaultLineIsJudgedAgainstItsTip(t *testing.T) {
	r := newRig(t, "F44", "F43")
	r.wantScope(t, r.run(push("refs/heads/ci/topic")...), "F44", f44Tip)
}

// C5: a work branch built on another protected line is judged against that line's tip.
func TestAWorkBranchOnAnotherLineIsJudgedAgainstThatLine(t *testing.T) {
	for _, line := range []string{"F43", "F45"} {
		r := newRig(t, line)
		r.wantScope(t, r.run(push("refs/heads/ci/topic")...), line, lineTips[line])
	}
}

// C6: a work branch that contains no protected line's tip is refused: its base is stale, and a
// diff against it would judge changes the line already has.
func TestAWorkBranchOnNoLineIsRefused(t *testing.T) {
	r := newRig(t)
	if code := r.run(push("refs/heads/ci/topic")...); code != ExitRefused {
		t.Fatalf("exit %d, stdout %q", code, r.out.String())
	}
	if r.out.String() != "" || !strings.Contains(r.err.String(), "merge F44") || !strings.Contains(r.err.String(), "F43") {
		t.Fatalf("stdout %q stderr %q", r.out.String(), r.err.String())
	}
}

// C7: a work branch that contains two lines other than the default names no one line, so it is
// refused rather than judged against a guess.
func TestAWorkBranchOnTwoOtherLinesIsRefused(t *testing.T) {
	r := newRig(t, "F43", "F45")
	if code := r.run(push("refs/heads/ci/topic")...); code != ExitRefused {
		t.Fatalf("exit %d, stdout %q", code, r.out.String())
	}
	if !strings.Contains(r.err.String(), "F43 F45") {
		t.Fatalf("stderr %q", r.err.String())
	}
}

// C8: a pull request is judged against its base branch's tip.
func TestAPullRequestIsJudgedAgainstItsBase(t *testing.T) {
	r := newRig(t)
	code := r.run("--event", "pull_request", "--ref", "refs/pull/7/merge", "--default", "F44", "--pr-base", "F43")
	r.wantScope(t, code, "F43", f43Tip)
}

// C8a: the release pull request (its head a release-<version> branch) has no diff base (the scope
// gate's release-pr trigger runs it in full); any other head is judged against its base's tip.
func TestAReleasePullRequestHasNoDiffBase(t *testing.T) {
	r := newRig(t)
	code := r.run("--event", "pull_request", "--ref", "refs/pull/7/merge", "--default", "F44", "--pr-base", "F44", "--pr-head", "release-44.2.0")
	r.wantScope(t, code, "", "")
	if len(r.git.ran) != 0 {
		t.Errorf("git asked %v", r.git.ran)
	}
	r = newRig(t)
	code = r.run("--event", "pull_request", "--ref", "refs/pull/7/merge", "--default", "F44", "--pr-base", "F44", "--pr-head", "feature")
	r.wantScope(t, code, "F44", f44Tip)
}

// C9: a pull request whose base is not on origin cannot be judged.
func TestAPullRequestWithAnUnknownBaseCannotBeJudged(t *testing.T) {
	r := newRig(t)
	code := r.run("--event", "pull_request", "--ref", "refs/pull/7/merge", "--default", "F44", "--pr-base", "gone")
	if code != ExitCannotRun || r.out.String() != "" {
		t.Fatalf("exit %d, stdout %q", code, r.out.String())
	}
}

// C10: git failing is a run that cannot judge, never a scope.
func TestAGitFailureCannotJudge(t *testing.T) {
	for _, broken := range []string{"rev-parse", "merge-base"} {
		r := newRig(t, "F44")
		r.git.broken = broken
		if code := r.run(push("refs/heads/ci/topic")...); code != ExitCannotRun || r.out.String() != "" {
			t.Fatalf("%s: exit %d, stdout %q", broken, code, r.out.String())
		}
	}
}

// C11: a missing policy cannot be judged.
func TestAMissingPolicyCannotJudge(t *testing.T) {
	r := newRig(t, "F44")
	r.policy = ""
	if code := r.run(push("refs/heads/ci/topic")...); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
}

// C12: bad usage is exit 2 with the usage on stderr; --help prints it on stdout.
func TestUsage(t *testing.T) {
	bad := [][]string{
		{},
		{"--event", "push"},
		{"--event", "schedule", "--ref", "refs/heads/x", "--default", "F44"},
		{"--event", "push", "--ref", "refs/heads/x", "--default", "F44", "--pr-base", "F44"},
		{"--event", "pull_request", "--ref", "refs/pull/1/merge", "--default", "F44"},
		{"--event", "push", "--ref", "HEAD", "--default", "F44"},
		{"--event", "push", "--ref", "refs/heads/x", "--default", "F44", "--stray"},
		{"--event", "push", "--ref", "refs/heads/x", "--default"},
		{"--event", "push", "--ref", "--default", "F44"},
		{"--event", "push", "--ref", "refs/heads/x", "--default", "F44", "--event", "push"},
		{"--event", "pull_request", "--ref", "refs/pull/1/merge", "--default", "F44", "--pr-base", "F44", "--before", before},
		{"--event", "workflow_dispatch", "--ref", "refs/heads/F44", "--default", "F44", "--before", before},
		{"--event", "workflow_dispatch", "--ref", "refs/heads/F44", "--default", "F44", "--pr-base", "F44"},
		{"--event", "push", "--ref", "refs/heads/F44", "--default", "F44", "--pr-head", "release-44.2.0"},
		{"--event", "push", "--ref", "refs/heads/F44", "--default", "F44", "--before", "not-a-sha"},
	}
	for _, args := range bad {
		r := newRig(t)
		if code := r.run(args...); code != ExitCannotRun || !strings.Contains(r.err.String(), "usage: qa-ci-scope") {
			t.Errorf("%q: exit %d, stderr %q", args, code, r.err.String())
		}
	}
	r := newRig(t)
	if code := r.run("--help"); code != ExitOK || !strings.HasPrefix(r.out.String(), "usage: qa-ci-scope") {
		t.Fatalf("--help: exit %d, stdout %q", code, r.out.String())
	}
}
