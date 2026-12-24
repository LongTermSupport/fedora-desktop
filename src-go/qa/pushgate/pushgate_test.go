package pushgate

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

const (
	tip       = "2222222222222222222222222222222222222222"
	old       = "3333333333333333333333333333333333333333"
	cwd       = "/repo"
	remoteURL = "git@github.com:owner/repo.git"
	runs      = "gh api repos/owner/repo/actions/workflows/qa.yml/runs?per_page=100&page=1 --jq " + runsFilter
	qa        = `"path":".github/workflows/qa.yml","event":"push","headSha":"` + tip + `"`
)

const policy = `cap = 10
warn_days = 3
fail_days = 7
exempt = ["F44", "F43", "F45"]
`

// fake answers each command by its argv; a command it was not told about fails the test.
type fake struct {
	t       *testing.T
	answers map[string]proc.Result
	errs    map[string]error
	ran     []string
}

func (f *fake) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	key := strings.Join(c.Argv, " ")
	if key == "git rev-parse --show-toplevel" {
		return proc.Result{Stdout: c.Dir + "\n"}, nil
	}
	f.ran = append(f.ran, key)
	if err, ok := f.errs[key]; ok {
		return proc.Result{}, err
	}
	res, ok := f.answers[key]
	if !ok && strings.HasPrefix(key, "git rev-list --format=raw ") {
		return proc.Result{}, nil // by default the push adds only signed commits (unsignedpush_test.go)
	}
	if !ok {
		f.t.Errorf("unexpected command %q", key)
		return proc.Result{Code: 1, Stderr: "unexpected"}, nil
	}
	return res, nil
}

type rig struct {
	t        *testing.T
	runner   *fake
	out, err bytes.Buffer
	env      map[string]string
	policy   string
	url      string
}

// newRig is a push whose verdict is CI's run of the commit, whatever files it changes.
func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		t: t, env: map[string]string{}, policy: policy, url: remoteURL,
		runner: &fake{t: t, answers: map[string]proc.Result{}, errs: map[string]error{}},
	}
	r.lineTips(knownTips)
	return r
}

// ranMentioning is whether any command run holds s anywhere in its argv.
func (r *rig) ranMentioning(s string) bool {
	for _, c := range r.runner.ran {
		if strings.Contains(c, s) {
			return true
		}
	}
	return false
}

// asked is whether any command run began with prefix.
func (r *rig) asked(prefix string) bool {
	for _, c := range r.runner.ran {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// listing is GitHub's answer listing these runs, each given as a JSON object's fields.
func listing(objects ...string) string {
	wrapped := make([]string, 0, len(objects))
	for _, o := range objects {
		wrapped = append(wrapped, "{"+o+"}")
	}
	return `{"totalCount":` + strconv.Itoa(len(objects)) + `,"runs":[` + strings.Join(wrapped, ",") + "]}"
}

// ci makes GitHub answer the runs of tip with these runs.
func (r *rig) ci(objects ...string) {
	r.runner.answers[runs] = proc.Result{Stdout: listing(objects...)}
}

func run(status, conclusion, created, link string) string {
	return qa + `,"status":"` + status + `","conclusion":"` + conclusion + `","createdAt":"` + created + `","htmlUrl":"` + link + `"`
}

func (r *rig) readFile(path string) ([]byte, error) {
	if path != filepath.Join(cwd, branchhygiene.PolicyFile) {
		return nil, errors.New("no such file " + path)
	}
	if r.policy == "" {
		return nil, os.ErrNotExist
	}
	return []byte(r.policy), nil
}

func (r *rig) run(stdin string) ExitCode {
	r.t.Helper()
	// By default a pushed commit is a merge on the ref's old tip (mergeonly_test.go).
	for _, line := range strings.Split(stdin, "\n") {
		if f := strings.Fields(line); len(f) == 4 {
			if _, set := r.runner.answers[parentsKey(f[1])]; !set {
				r.runner.answers[parentsKey(f[1])] = proc.Result{Stdout: f[1] + " " + f[3] + " " + old + "\n"}
			}
		}
	}
	return Main(context.Background(), []string{"origin", r.url}, Env{
		Stdin:    strings.NewReader(stdin),
		Stdout:   &r.out,
		Stderr:   &r.err,
		Runner:   r.runner,
		Cwd:      cwd,
		Getenv:   func(k string) string { return r.env[k] },
		ReadFile: r.readFile,
	})
}

func (r *rig) text() string { return r.out.String() + r.err.String() }

func (r *rig) says(want ...string) {
	r.t.Helper()
	for _, w := range want {
		if !strings.Contains(r.text(), w) {
			r.t.Errorf("%q missing from:\n%s", w, r.text())
		}
	}
}

const pushF44 = "refs/heads/F44 " + tip + " refs/heads/F44 " + old + "\n"

func TestAProtectedBranchMovesToACommitCIPassed(t *testing.T) {
	r := newRig(t)
	r.ci(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("refs/heads/F44", tip[:12], "https://example.com/run/1")
}

// A documentation-only commit is judged by CI's run like any other (issue #362): the gate runs
// no local check and reads no file list, only the run's conclusion.
func TestADocsOnlyCommitIsJudgedByItsCIRunAlone(t *testing.T) {
	r := newRig(t)
	r.ci(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/docs"))
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	// git is asked for the protected lines' tips (the ci/-branch rule); no local QA check runs.
	if r.asked("./") || r.asked(cwd) || r.ranMentioning("qa-changed") {
		t.Fatalf("ran a local check: %v", r.runner.ran)
	}
	r.says("CI's QA run passed", "https://example.com/run/docs")
}

// GitHub answers a filtered runs listing (head_sha, event) from an index that lags by hours
// (issue #491): the gate finds the run through the workflow's unfiltered listing and never asks
// GitHub to filter.
func TestARunTheFilteredListingCannotSeeIsFound(t *testing.T) {
	r := newRig(t)
	// Split so the rule github-runs-filtered-lookup does not read the refused form as a use.
	filtered := "gh api repos/owner/repo/actions/runs?" + "head_sha=" + tip + "&event=push&per_page=100 --jq " + runsFilter
	r.runner.answers[filtered] = proc.Result{Stdout: listing()}
	r.ci(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if slices.Contains(r.runner.ran, filtered) {
		t.Fatalf("asked GitHub to filter the runs listing: %v", r.runner.ran)
	}
}

// page answers page n of the workflow's runs with these runs, of total runs in all.
func (r *rig) page(n, total int, objects ...string) {
	wrapped := make([]string, 0, len(objects))
	for _, o := range objects {
		wrapped = append(wrapped, "{"+o+"}")
	}
	key := "gh api repos/owner/repo/actions/workflows/qa.yml/runs?per_page=100&page=" + strconv.Itoa(n) + " --jq " + runsFilter
	r.runner.answers[key] = proc.Result{Stdout: `{"totalCount":` + strconv.Itoa(total) + `,"runs":[` + strings.Join(wrapped, ",") + "]}"}
}

// ghAsked is the questions put to GitHub.
func (r *rig) ghAsked() []string {
	var out []string
	for _, c := range r.runner.ran {
		if strings.HasPrefix(c, "gh ") {
			out = append(out, c)
		}
	}
	return out
}

// others is a full page of passing runs of another commit.
func others() []string {
	out := make([]string, 0, runsPage)
	for range runsPage {
		out = append(out, strings.Replace(run("completed", "success", "2026-11-11T12:00:00Z", "https://example.com/run/other"), tip, old, 1))
	}
	return out
}

func TestTheListingIsReadPageByPage(t *testing.T) {
	r := newRig(t)
	r.page(1, 101, others()...)
	r.page(2, 101, run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("https://example.com/run/1")
}

// A commit CI never ran is refused with the way out: a fresh ci/ branch at the line's tip
// (issue 564). Every push runs QA since #362, so the refusal blames no push filter.
func TestNoRunForACommitNamesTheWayOut(t *testing.T) {
	r := newRig(t)
	r.ci()
	if code := r.run(pushF44); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if strings.Contains(r.text(), "push filter") {
		t.Fatalf("the refusal blames a push filter qa.yml no longer has: %s", r.text())
	}
	r.says("no QA run on GitHub for "+tip[:12],
		"fresh ci/<topic> branch started at the line's tip",
		"a NEW ci/ branch",
		"git push origin "+old+":refs/heads/ci/<topic>")
}

func TestTheSearchStopsAtItsBound(t *testing.T) {
	r := newRig(t)
	for n := 1; n <= runsPages; n++ {
		r.page(n, 10000, others()...)
	}
	if code := r.run(pushF44); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("no QA run", strconv.Itoa(runsPages*runsPage))
	if asked := r.ghAsked(); len(asked) != runsPages {
		t.Fatalf("asked %d pages, want %d: %v", len(asked), runsPages, asked)
	}
}

func TestAPassFoundEndsTheSearch(t *testing.T) {
	r := newRig(t)
	full := others()
	full[0] = run("completed", "success", "2026-11-11T13:00:00Z", "https://example.com/run/1")
	r.page(1, 10000, full...)
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if asked := r.ghAsked(); len(asked) != 1 {
		t.Fatalf("asked %v after a pass was found", asked)
	}
}

func TestAnOlderPassOnALaterPageCounts(t *testing.T) {
	r := newRig(t)
	full := others()
	full[0] = run("completed", "failure", "2026-11-11T13:00:00Z", "https://example.com/run/new")
	r.page(1, 101, full...)
	r.page(2, 101, run("completed", "success", "2026-11-11T09:00:00Z", "https://example.com/run/old"))
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestAListingCutShortCannotJudge(t *testing.T) {
	r := newRig(t)
	r.page(1, 150, others()...)
	r.page(2, 150, run("completed", "failure", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	if code := r.run(pushF44); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestEveryProtectedBranchOfThePolicyIsJudged(t *testing.T) {
	for _, branch := range []string{"F43", "F45"} {
		r := newRig(t)
		r.ci()
		if code := r.run("refs/heads/x " + tip + " refs/heads/" + branch + " " + old + "\n"); code != ExitRefused {
			t.Fatalf("%s: exit %d: %s", branch, code, r.text())
		}
		r.says("<merge-sha>:" + branch)
	}
}

func TestAnyPassingRunOfTheCommitIsEnough(t *testing.T) {
	r := newRig(t)
	r.ci(run("completed", "failure", "2026-11-11T11:00:00Z", "https://example.com/run/2"),
		run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
}

func TestACommitCIHasNotPassedIsRefusedSayingWhy(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []string
		want []string
	}{
		{"missing", nil, []string{"no QA run"}},
		{"in progress", []string{run("in_progress", "", "2026-11-11T10:00:00Z", "https://example.com/run/3")}, []string{"in_progress", "https://example.com/run/3"}},
		{"queued", []string{run("queued", "", "2026-11-11T10:00:00Z", "https://example.com/run/3")}, []string{"queued", "https://example.com/run/3"}},
		{"failed", []string{run("completed", "failure", "2026-11-11T10:00:00Z", "https://example.com/run/4")}, []string{"failure", "https://example.com/run/4"}},
		{"cancelled", []string{run("completed", "cancelled", "2026-11-11T10:00:00Z", "https://example.com/run/5")}, []string{"cancelled", "https://example.com/run/5"}},
		{"the newest of several", []string{
			run("completed", "failure", "2026-11-11T09:00:00Z", "https://example.com/run/old"),
			run("in_progress", "", "2026-11-11T10:00:00Z", "https://example.com/run/new"),
		}, []string{"in_progress", "https://example.com/run/new"}},
		{"another workflow's pass", []string{strings.Replace(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/6"), "qa.yml", "other.yml", 1)}, []string{"no QA run"}},
		{"a pull request's pass", []string{strings.Replace(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/7"), `"push"`, `"pull_request"`, 1)}, []string{"no QA run"}},
		{"another commit's pass", []string{strings.Replace(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/8"), tip, old, 1)}, []string{"no QA run"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.ci(tc.runs...)
			if code := r.run(pushF44); code != ExitRefused {
				t.Fatalf("exit %d: %s", code, r.text())
			}
			r.says(append(tc.want, RuleID, tip[:12], "refs/heads/ci/", mergeRunSelect, "gh run watch <run-id> --interval 60", "git merge --no-ff -S", "<merge-sha>:F44")...)
		})
	}
}

func TestANonProtectedRefNeedsNoVerdict(t *testing.T) {
	r := newRig(t)
	if code := r.run("refs/heads/F44 " + tip + " refs/heads/feat/topic " + prepush.ZeroID + "\n" +
		"refs/tags/44.1.0 " + tip + " refs/tags/44.1.0 " + prepush.ZeroID + "\n"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if len(r.runner.ran) != 0 {
		t.Fatalf("asked %v for a push to no protected branch", r.runner.ran)
	}
}

func TestADeletionAPushOfNothingNewAndNoRefsPass(t *testing.T) {
	for name, stdin := range map[string]string{
		"deletion":    "(delete) " + prepush.ZeroID + " refs/heads/F44 " + old + "\n",
		"nothing new": "refs/heads/F44 " + old + " refs/heads/F44 " + old + "\n",
		"no refs":     "",
	} {
		r := newRig(t)
		if code := r.run(stdin); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", name, code, r.text())
		}
		if len(r.runner.ran) != 0 {
			t.Fatalf("%s: asked %v", name, r.runner.ran)
		}
	}
}

func TestEveryRefIsJudged(t *testing.T) {
	r := newRig(t)
	r.ci(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
	other := "5555555555555555555555555555555555555555"
	code := r.run(pushF44 + "refs/heads/x " + other + " refs/heads/F43 " + old + "\n")
	if code != ExitRefused {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("refs/heads/F43", other[:12])
}

func TestGHFailingCannotJudge(t *testing.T) {
	for name, set := range map[string]func(*rig){
		"no gh":    func(r *rig) { r.runner.errs[runs] = errors.New(`exec: "gh": executable file not found in $PATH`) },
		"not JSON": func(r *rig) { r.runner.answers[runs] = proc.Result{Stdout: "<html>"} },
		"cut short": func(r *rig) {
			r.runner.answers[runs] = proc.Result{Stdout: `{"total_count":101,"workflow_runs":[]}`}
		},
		"timed out":     func(r *rig) { r.runner.answers[runs] = proc.Result{TimedOut: true, Code: -1} },
		"bad timestamp": func(r *rig) { r.ci(run("completed", "failure", "yesterday", "https://example.com/run/1")) },
	} {
		r := newRig(t)
		set(r)
		if code := r.run(pushF44); code != ExitCannotRun {
			t.Errorf("%s: exit %d: %s", name, code, r.text())
		}
	}
}

func TestUnauthenticatedGHIsReported(t *testing.T) {
	r := newRig(t)
	r.runner.answers[runs] = proc.Result{Code: 4, Stderr: "gh: To get started with GitHub CLI, please run:  gh auth login"}
	if code := r.run(pushF44); code != ExitCannotRun {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	r.says("gh auth login")
}

func TestTheRepositoryIsReadFromTheRemoteURL(t *testing.T) {
	for _, u := range []string{
		"git@github.com:owner/repo.git",
		"git@github.com:owner/repo",
		"https://github.com/owner/repo.git",
		"https://github.com/owner/repo",
		"ssh://git@github.com/owner/repo.git",
		"ssh://git@github.com:22/owner/repo.git",
	} {
		r := newRig(t)
		r.url = u
		r.ci(run("completed", "success", "2026-11-11T10:00:00Z", "https://example.com/run/1"))
		if code := r.run(pushF44); code != ExitOK {
			t.Errorf("%s: exit %d: %s", u, code, r.text())
		}
	}
	for _, u := range []string{"/srv/git/remote.git", "file:///srv/git/remote.git", "https://example.com/a/b/c.git", "git@github.com:repo.git", "https://github.com/owner/.git"} {
		r := newRig(t)
		r.url = u
		if code := r.run(pushF44); code != ExitCannotRun {
			t.Errorf("%s: exit %d: %s", u, code, r.text())
		}
	}
}

func TestAPolicyThatCannotBeReadCannotJudge(t *testing.T) {
	for name, body := range map[string]string{"missing": "", "malformed": "exempt = 3\n"} {
		r := newRig(t)
		r.policy = body
		if code := r.run(pushF44); code != ExitCannotRun {
			t.Errorf("%s: exit %d: %s", name, code, r.text())
		}
	}
}

// The checkout's own policy protects the release and architecture lines and nothing a work
// branch is called.
func TestTheRepositorysPolicyProtectsTheReleaseLines(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	pol, err := branchhygiene.ReadPolicy(os.ReadFile, root)
	if err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]bool{
		"refs/heads/F44": true, "refs/heads/F43": true, "refs/heads/F44-arm": false,
		"refs/heads/ci/topic": false, "refs/heads/feat/F44": false, "refs/tags/F44": false,
	} {
		if got := protected(pol, ref) != ""; got != want {
			t.Errorf("%s protected = %t, want %t", ref, got, want)
		}
	}
}

func TestAnExemptionIsNamedAndPasses(t *testing.T) {
	r := newRig(t)
	r.env[ExemptEnv] = "release commit, judged by CI on its pull request"
	if code := r.run(pushF44); code != ExitOK {
		t.Fatalf("exit %d: %s", code, r.text())
	}
	if !strings.Contains(r.err.String(), "release commit, judged by CI") || len(r.runner.ran) != 0 {
		t.Fatalf("an exemption must be printed with its reason and judge nothing: %s %v", r.err.String(), r.runner.ran)
	}
}

func TestBadUsageAndBadStdinCannotRun(t *testing.T) {
	r := newRig(t)
	if code := Main(context.Background(), nil, Env{Stdin: strings.NewReader(""), Stdout: &r.out, Stderr: &r.err, Runner: r.runner, Cwd: cwd, Getenv: func(string) string { return "" }, ReadFile: r.readFile}); code != ExitCannotRun {
		t.Fatalf("no remote: exit %d", code)
	}
	if code := r.run("refs/heads/F44 " + tip + "\n"); code != ExitCannotRun {
		t.Fatalf("a short ref line: exit %d", code)
	}
}

func TestHelpIsTheUsageOnStdout(t *testing.T) {
	r := newRig(t)
	if code := Main(context.Background(), []string{"--help"}, Env{Stdout: &r.out, Stderr: &r.err, Getenv: func(string) string { return "" }}); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(r.out.String(), "usage: qa-push-gate ") {
		t.Fatalf("usage: %s", r.out.String())
	}
}

// watchRunID is a run id named to a run watch: a placeholder or a shell variable.
var watchRunID = regexp.MustCompile(`^("?\$|<run-id>$|<id>$)`)

// mergeRunSelect is how the printed flow finds the merge commit's own run: by its sha, from the
// unfiltered listing (rule github-runs-filtered-lookup).
const mergeRunSelect = `select(.headSha == "<merge-sha>" and .event == "push")`

// watchArgs answers the words after a run watch command on a line, and whether there is one.
func watchArgs(line string) ([]string, bool) {
	fields := strings.Fields(line)
	for i := 0; i+2 < len(fields); i++ {
		if strings.Trim(fields[i], "`'\"") == "gh" && fields[i+1] == "run" && fields[i+2] == "watch" {
			return fields[i+3:], true
		}
	}
	return nil, false
}

// bareRunWatches answers each line of text that watches a run with no run id. Straight after a
// merge commit's push to a ci/ branch, a watch that names no run can pick the branch's earlier
// run, which GitHub cancels, and --exit-status exits 0 on a cancelled run.
func bareRunWatches(text string) []string {
	var bare []string
	for _, line := range strings.Split(text, "\n") {
		args, found := watchArgs(line)
		if !found {
			continue
		}
		named := false
		for _, f := range args {
			if watchRunID.MatchString(f) {
				named = true
				break
			}
		}
		if !named {
			bare = append(bare, strings.TrimSpace(line))
		}
	}
	return bare
}

// heldBareWatches are the bare watches left in place on purpose, each keyed by its file and
// holding the exact line. A row that matches no line fails the test, so none outlives its line.
var heldBareWatches = map[string]string{
	// The owner's file; held until the owner approves the run-by-sha wording (issue #688).
	// Remove this row when CLAUDE.md is changed.
	"CLAUDE.md": "3. `gh run watch --interval 60` (or `gh run list --workflow qa.yml`); never poll GitHub more",
}

// scannedForWatches is whether a tracked file is first-party text the landing flow may be taught
// in: a document, script, workflow or Go source, outside vendored trees, scratch, plan journals,
// the semgrep fixtures (which hold bad examples on purpose) and this test (which does too).
func scannedForWatches(path string) bool {
	switch filepath.Ext(path) {
	case ".md", ".bash", ".sh", ".yml", ".yaml", ".j2", ".go":
	default:
		return false
	}
	switch {
	case strings.HasPrefix(path, "untracked/"), strings.Contains("/"+path, "/vendor/"),
		strings.HasPrefix(path, "CLAUDE/Plan/") && strings.Contains(path, "/JOURNAL/"),
		strings.HasPrefix(path, ".semgrep/") && filepath.Ext(path) != ".yml",
		path == "src-go/qa/pushgate/pushgate_test.go":
		return false
	}
	return true
}

func TestOnlyFirstPartyTextIsScannedForWatches(t *testing.T) {
	for path, want := range map[string]bool{
		"CLAUDE/QA.md": true, "scripts/x.bash": true, ".github/workflows/qa.yml": true, "src-go/a.go": true,
		"vars/a.yaml": true, "files/a.conf.j2": true,
		".semgrep/gh-poll.yml": true, ".semgrep/gh-poll.fixture": false, ".semgrep/x.bash": false,
		"src-go/vendor/m/a.go": false, "untracked/a.md": false, "CLAUDE/Plan/00001-x/JOURNAL/a.md": false,
		"CLAUDE/Plan/00001-x/PLAN.md": true, "src-go/qa/pushgate/pushgate_test.go": false, "a.txt": false,
	} {
		if got := scannedForWatches(path); got != want {
			t.Errorf("%s scanned = %t, want %t", path, got, want)
		}
	}
}

// The landing flow pushgate prints waits on the merge commit's own run, found by its sha, never
// on whatever run a bare watch picks.
func TestTheCIWaitNamesTheMergeCommitsRun(t *testing.T) {
	refusal := newRig(t)
	refusal.ci(run("completed", "cancelled", "2026-11-11T10:00:00Z", "https://example.com/run/5"))
	if code := refusal.run(pushF44); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, refusal.text())
	}
	merge := newRig(t)
	merge.parents(f44Tip)
	if code := merge.run(moveF44); code != ExitRefused {
		t.Fatalf("exit %d: %s", code, merge.text())
	}
	for name, text := range map[string]string{
		"the usage text": usageText, "the CI refusal": refusal.text(), "the merge refusal": merge.text(),
	} {
		if !strings.Contains(text, mergeRunSelect) {
			t.Errorf("%s does not find the run by the merge commit (%s):\n%s", name, mergeRunSelect, text)
		}
		if !strings.Contains(text, ciWaitNoRun) {
			t.Errorf("%s does not say what to do while the merge commit has no run yet:\n%s", name, text)
		}
		for _, line := range bareRunWatches(text) {
			t.Errorf("%s waits on no named run: %s", name, line)
		}
	}
}

// scannedTexts answers each tracked file scannedForWatches takes, by path, read from the checkout.
func scannedTexts(t *testing.T) map[string]string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := gittree.Open(context.Background(), proc.OS{}, filepath.EvalSymlinks, root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := proc.OS{}.Run(context.Background(), tree.Cmd("ls-files", "-z"))
	if err != nil || res.Code != 0 {
		t.Fatalf("git ls-files: %v (exit %d) %s", err, res.Code, res.Stderr)
	}
	texts := map[string]string{}
	for _, path := range strings.Split(strings.TrimSuffix(res.Stdout, "\x00"), "\x00") {
		if !scannedForWatches(path) {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		texts[path] = string(body)
	}
	if len(texts) == 0 {
		t.Fatal("no tracked file was scanned")
	}
	return texts
}

// No tracked first-party document or script teaches a bare watch, but the held rows; a held row
// that matches no line any more fails, so it cannot outlive its line.
func TestNoTrackedTextWaitsOnABareRun(t *testing.T) {
	held := map[string]bool{}
	for path, text := range scannedTexts(t) {
		for _, line := range bareRunWatches(text) {
			if want, ok := heldBareWatches[path]; ok && line == want {
				held[path] = true
				continue
			}
			t.Errorf("%s waits on no named run: %s", path, line)
		}
	}
	for path, line := range heldBareWatches {
		if !held[path] {
			t.Errorf("held row for %s matches no line any more, remove it: %s", path, line)
		}
	}
}

func TestABareRunWatchIsFound(t *testing.T) {
	for line, bare := range map[string]bool{
		"gh run watch --interval 60":                       true,
		"3. `gh run watch --interval 60` (or gh run list)": true,
		"gh run watch <run-id> --interval 60":              false,
		"gh run watch <id> --exit-status --interval 60":    false,
		`gh run watch "$id" --interval 60`:                 false,
		`gh run watch "$(gh run list -q .x)" -i 60`:        false,
		"gh run list --workflow qa.yml":                    false,
		"a watch that names no run":                        false,
	} {
		if got := len(bareRunWatches(line)) == 1; got != bare {
			t.Errorf("%q bare = %t, want %t", line, got, bare)
		}
	}
}
