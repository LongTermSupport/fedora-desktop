// Package pushgate is the pre-push gate on CI's QA verdict (rule push-without-qa-verdict): a
// protected branch moves only to a commit that GitHub CI's QA workflow (.github/workflows/qa.yml)
// passed on a push. Work reaches a protected branch through a branch: the commit is pushed to
// ci/<topic>, CI judges it there against the line's tip (src-go/qa/ciscope; the scope gate,
// actions-qa scope, runs ./scripts/qa-changed.bash in diff mode, or the full suite when the change
// is to what judges everything), and that same commit is then pushed to the protected branch,
// whose own push CI judges again against the head before it. Either run of the commit counts: the
// gate reads the workflow run's conclusion, never a check by name, so the name of qa.yml's
// verdict job (QA) is not its concern.
//
// The protected branches are the release and architecture lines that scripts/branch-policy.toml
// exempts (read by branchhygiene.ReadPolicy, as branch hygiene and branch-delete-list read it).
// A push to any other ref, a deletion and a push that leaves a branch's tip where it was are not
// judged. GitHub is asked through gh for the QA workflow's runs, unfiltered and newest first
// (a filtered listing lags by hours, issue #491), and the push runs of the commit are kept here,
// so a pull request's run, which judges a merge of the commit rather than the commit, never
// counts. Any run of the commit that completed with success passes it; otherwise the newest run
// is named with its state (queued, in progress, failed, cancelled) and its URL.
//
// A docs-only range gets no CI run, because qa.yml's push trigger filters documentation out, so
// it is judged locally instead. The range is the files changed between the protected branch's
// tip on the remote (the ref line's old id) and the pushed commit, a rename counting both paths
// and a deletion its path; it is docs-only when the push filter of qa.yml, read the way GitHub
// reads it (filter.go), leaves out every one of them both at the branch's tip on the remote and
// at the pushed commit, so a push cannot widen the filter to approve itself. Then, when the checkout
// is that commit with nothing changed or untracked, ./scripts/qa-changed.bash --base <old tip>
// runs over the range: a pass lets the push go, a failure refuses it. Whatever stops the gate
// knowing (a new branch, qa.yml or its filter unreadable, a pattern outside the matcher, the
// range not computable, the checkout elsewhere or dirty) fails closed: CI's run is required, as
// for any other range, and stderr says why.
package pushgate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/prepush"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
)

// ExitCode is the gate's status: git refuses the push on any but ExitOK.
type ExitCode int

// 0 the push may go, 1 refused, 2 the gate could not judge (bad usage, an unreadable policy, a
// remote that names no GitHub repository, gh failing or unauthenticated).
const (
	ExitOK        ExitCode = 0
	ExitRefused   ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// RuleID is the identifier every refusal carries; CLAUDE/QA.md documents it.
const RuleID = "push-without-qa-verdict"

// ExemptEnv names the variable that lets an owner's tool push without a verdict, with the reason
// as its value; the reason is printed. Agents never set it.
const ExemptEnv = "QA_PUSH_GATE_EXEMPT"

// QAWorkflow is the workflow whose push run is CI's QA verdict on a commit.
const QAWorkflow = ".github/workflows/qa.yml"

// ghTimeout bounds one question to GitHub.
const ghTimeout = 60 * time.Second

const short = 12

// runsPage is the runs asked for per page, GitHub's most; runsPages bounds the pages read, newest
// first. A page holds about a week of qa.yml runs, so the bound reaches back about three weeks.
const (
	runsPage  = 100
	runsPages = 3
)

const usageText = `usage: qa-push-gate REMOTE [URL]   (git's pre-push arguments; the ref lines on stdin)

The pre-push gate on CI's QA verdict (rule ` + RuleID + `). A protected branch (one exempt in
` + branchhygiene.PolicyFile + `) moves only to a commit that GitHub CI's QA workflow (` + QAWorkflow + `)
completed with success on a push. Push the commit to a ci/<topic> branch first (a push to any
other work branch runs no CI), wait for CI, then push that same commit to the protected branch.
The ci/ branch starts at the line's tip (rule ` + CIBranchRuleID + `): created at a commit the
remote already holds, it carries no commit, and qa.yml's push filter would see no changed file:

  git push origin origin/F44:refs/heads/ci/<topic>
  git push origin HEAD:refs/heads/ci/<topic>
  gh run watch --interval 60   (or: gh run list --workflow qa.yml)
  git push origin <sha>:F44
  git push origin --delete ci/<topic>

A docs-only range (every file it changes left out by the push filter of ` + QAWorkflow + `,
both at the branch's tip and at the pushed commit, so CI never runs it) is judged locally instead, from a clean checkout of
the commit: ./` + docsCheckScript + ` --base <the branch's tip on the remote>. Its pass
lets the push go; its failure refuses it. When the gate cannot know (a new branch, an unreadable
filter, a dirty checkout or one elsewhere), CI's run is required and stderr says why.

A push to any other ref, a deletion, or a push that leaves a branch where it was is not judged.

` + ExemptEnv + `=<reason>  an owner's tool pushing without a verdict; the reason is printed.

Exit codes: 0 the push may go, 1 refused, 2 the gate could not judge.
`

// Env is what the gate touches: the hook's stdin, the streams, gh, the checkout's policy file
// and the environment.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Runner         proc.Runner
	Cwd            string
	Getenv         func(string) string
	ReadFile       func(path string) ([]byte, error)
	// Clock times the wait for the ref lines on Stdin; nil is the real clock.
	Clock stdinread.Clock
}

// refusal is a push the gate refuses; anything else that goes wrong is a run that cannot judge.
type refusal struct{ msg string }

func (r *refusal) Error() string { return r.msg }

func refuse(format string, args ...any) error {
	return &refusal{msg: fmt.Sprintf(format, args...)}
}

type gate struct {
	env    Env
	errOut *emit.Emitter
	remote string
	url    string
	pol    *branchhygiene.Policy
}

// Main judges one pre-push run: args are git's (REMOTE, then URL), the ref lines on stdin.
func Main(ctx context.Context, args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	code := judge(ctx, args, env, out, errOut)
	return emit.Finish(out, errOut, code, ExitCannotRun)
}

func judge(ctx context.Context, args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		out.Block(usageText)
		return ExitOK
	}
	if len(args) == 0 || args[0] == "" || len(args) > 2 {
		errOut.Line("ERROR: qa-push-gate: expected REMOTE [URL]")
		errOut.Block(usageText)
		return ExitCannotRun
	}
	if reason := env.Getenv(ExemptEnv); reason != "" {
		errOut.Line("⚠ qa-push-gate: exempt (" + ExemptEnv + "): " + reason)
		return ExitOK
	}
	refs, err := prepush.ReadStdin(env.Stdin, stdinread.Options{Prog: "qa-push-gate", Err: env.Stderr, GiveUpAfter: stdinread.PipedGiveUp, Clock: env.Clock})
	if err != nil {
		errOut.Line("ERROR: qa-push-gate: " + err.Error())
		return ExitCannotRun
	}
	g := &gate{env: env, errOut: errOut, remote: args[0], url: args[len(args)-1]}
	judged := 0
	for _, ref := range refs {
		if code, stop := g.judgeShape(ctx, ref); stop {
			return code
		}
		branch, passed, err := g.judgeRef(ctx, ref)
		if refused, ok := errors.AsType[*refusal](err); ok {
			g.refused(errOut, ref, branch, refused.msg)
			return ExitRefused
		}
		if err != nil {
			errOut.Line("ERROR: qa-push-gate: " + ref.RemoteRef + ": " + err.Error())
			return ExitCannotRun
		}
		if passed != "" {
			out.Line("✓ qa-push-gate: " + ref.RemoteRef + " at " + ref.LocalID[:short] + ": " + passed)
			judged++
		}
	}
	if judged == 0 {
		out.Line("✓ qa-push-gate: no protected branch moves")
	}
	return ExitOK
}

// judgeShape runs the checks that need no CI verdict: where a new ci/ branch starts and whether
// the commits it takes are signed. stop is true when the push is refused or cannot be judged, and
// code is then its exit code.
func (g *gate) judgeShape(ctx context.Context, ref prepush.Ref) (code ExitCode, stop bool) {
	err := g.ciBranchStart(ctx, ref)
	if c, ok := errors.AsType[*ciStartRefusal](err); ok {
		g.ciStartRefused(c)
		return ExitRefused, true
	}
	if err == nil {
		err = g.unsignedCommits(ctx, ref)
		if u, ok := errors.AsType[*unsignedRefusal](err); ok {
			g.unsignedRefused(u)
			return ExitRefused, true
		}
	}
	if err != nil {
		g.errOut.Line("ERROR: qa-push-gate: " + ref.RemoteRef + ": " + err.Error())
		return ExitCannotRun, true
	}
	return ExitOK, false
}

func (g *gate) refused(errOut *emit.Emitter, ref prepush.Ref, branch, msg string) {
	errOut.Line("✗ qa-push-gate [" + RuleID + "]: " + ref.RemoteRef + " at " + ref.LocalID[:short] + ": " + msg)
	errOut.Line("  " + branch + " is protected: it moves only to a commit CI passed on a push. Push the commit")
	errOut.Line("  to a NEW ci/ branch started at " + branch + "'s tip (a ci/ branch that already holds the commit's parent runs no CI for a docs-only follow-up), wait for CI, then push that same commit to " + branch + ":")
	start := ref.RemoteID
	if start == prepush.ZeroID {
		start = "<the line's tip>"
	}
	errOut.Line("    git push " + g.remote + " " + start + ":refs/heads/ci/<topic>")
	errOut.Line("    git push " + g.remote + " " + ref.LocalID + ":refs/heads/ci/<topic>")
	errOut.Line("    gh run watch --interval 60    (or: gh run list --workflow qa.yml)")
	errOut.Line("    git push " + g.remote + " " + ref.LocalID + ":" + branch)
	errOut.Line("  See CLAUDE/QA.md#" + RuleID)
}

// judgeRef answers the protected branch a ref moves and the verdict that lets it move (CI's
// passing run of its new tip, or the local docs check of a docs-only range); a ref that moves no
// protected branch answers "", "".
func (g *gate) judgeRef(ctx context.Context, ref prepush.Ref) (string, string, error) {
	if ref.Deletes() || ref.LocalID == ref.RemoteID {
		return "", "", nil
	}
	pol, err := g.policy()
	if err != nil {
		return "", "", err
	}
	branch := protected(pol, ref.RemoteRef)
	if branch == "" {
		return "", "", nil
	}
	repo, err := repoOf(g.url)
	if err != nil {
		return branch, "", err
	}
	if verdict, ok, err := g.localDocsVerdict(ctx, ref); err != nil || ok {
		return branch, verdict, err
	}
	passed, err := g.ciVerdict(ctx, repo, ref.LocalID)
	if err != nil {
		return branch, "", err
	}
	return branch, "CI's QA run passed: " + passed, nil
}

// protected is the branch name when ref is a branch the policy exempts, else "".
func protected(pol branchhygiene.Policy, ref string) string {
	name, ok := strings.CutPrefix(ref, "refs/heads/")
	if !ok || !slices.Contains(pol.Exempt, name) {
		return ""
	}
	return name
}

func (g *gate) policy() (branchhygiene.Policy, error) {
	if g.pol == nil {
		pol, err := branchhygiene.ReadPolicy(g.env.ReadFile, g.env.Cwd)
		if err != nil {
			return branchhygiene.Policy{}, err
		}
		g.pol = &pol
	}
	return *g.pol, nil
}

var repoPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// repoOf is the OWNER/REPO a GitHub remote URL names: scp-like ([user@]host:owner/repo) or an
// ssh, https or git URL, with or without .git.
func repoOf(remote string) (string, error) {
	path, ok := remotePath(remote)
	parts := strings.Split(strings.TrimSuffix(path, ".git"), "/")
	if !ok || len(parts) != 2 || !validPart(parts[0]) || !validPart(parts[1]) {
		return "", fmt.Errorf("remote URL %q names no GitHub OWNER/REPO", remote)
	}
	return parts[0] + "/" + parts[1], nil
}

// remotePath is the repository path of a network remote URL, without its leading slash.
func remotePath(remote string) (string, bool) {
	if !strings.Contains(remote, "://") {
		host, rest, ok := strings.Cut(remote, ":")
		return rest, ok && host != "" && !strings.Contains(host, "/")
	}
	u, err := url.Parse(remote)
	if err != nil || u.Host == "" || !slices.Contains([]string{"ssh", "https", "http", "git"}, u.Scheme) {
		return "", false
	}
	return strings.TrimPrefix(u.Path, "/"), true
}

func validPart(s string) bool {
	return repoPart.MatchString(s) && s != "." && s != ".."
}

// runsFilter is gh's --jq projection of GitHub's workflow-runs listing into the fields the gate
// reads, renamed from GitHub's snake_case to this module's JSON case.
const runsFilter = `{totalCount: .total_count, runs: [.workflow_runs[] | {path, event, headSha: .head_sha, status, conclusion, createdAt: .created_at, htmlUrl: .html_url}]}`

type workflowRun struct {
	Path       string `json:"path"`
	Event      string `json:"event"`
	HeadSHA    string `json:"headSha"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	CreatedAt  string `json:"createdAt"`
	HTMLURL    string `json:"htmlUrl"`
}

type runList struct {
	TotalCount *int          `json:"totalCount"`
	Runs       []workflowRun `json:"runs"`
}

// ciVerdict is the URL of a passing push run of the QA workflow on sha, a refusal naming why
// there is none, or an error when GitHub could not be asked.
func (g *gate) ciVerdict(ctx context.Context, repo, sha string) (string, error) {
	runs, err := g.qaRuns(ctx, repo, sha)
	if err != nil {
		return "", err
	}
	if len(runs) == 0 {
		return "", refuse("no QA run on GitHub for %s among the newest %d runs of %s: CI has not run it on a push of this commit. "+
			"A docs-only commit pushed on top of a ci/ branch that already ran CI starts no run (the push filter of %s sees only documentation): "+
			"push the commit to a fresh ci/<topic> branch started at the line's tip, as below", sha[:short], runsPage*runsPages, QAWorkflow, QAWorkflow)
	}
	if i := slices.IndexFunc(runs, func(r workflowRun) bool { return r.Status == "completed" && r.Conclusion == "success" }); i >= 0 {
		return runs[i].HTMLURL, nil
	}
	newest := runs[0]
	if newest.Status != "completed" {
		return "", refuse("CI's QA run of %s is %s, not finished: %s", sha[:short], newest.Status, newest.HTMLURL)
	}
	return "", refuse("CI's QA run of %s concluded %s: %s", sha[:short], newest.Conclusion, newest.HTMLURL)
}

type datedRun struct {
	run workflowRun
	at  time.Time
}

// qaRuns is the push runs of the QA workflow on sha, newest first. GitHub answers a filtered
// runs listing (head_sha, event) from an index that can lag by hours (issue #491), so the
// workflow's unfiltered listing is read, newest first, and matched here: page by page until a
// passing run of sha is found, the listing ends, or runsPages pages are read.
func (g *gate) qaRuns(ctx context.Context, repo, sha string) ([]workflowRun, error) {
	var found []datedRun
	for page := 1; page <= runsPages; page++ {
		list, endpoint, err := g.listPage(ctx, repo, page)
		if err != nil {
			return nil, err
		}
		ofSHA, err := pushRunsOf(list.Runs, sha)
		if err != nil {
			return nil, fmt.Errorf("gh api %s: %w", endpoint, err)
		}
		found = append(found, ofSHA...)
		passed := slices.ContainsFunc(ofSHA, func(d datedRun) bool { return d.run.Status == "completed" && d.run.Conclusion == "success" })
		listed := (page-1)*runsPage + len(list.Runs)
		if len(list.Runs) < runsPage && listed < *list.TotalCount {
			return nil, fmt.Errorf("gh api %s: the listing is not whole (%d runs listed of the %d it counts)", endpoint, listed, *list.TotalCount)
		}
		if passed || len(list.Runs) < runsPage {
			break
		}
	}
	slices.SortStableFunc(found, func(a, b datedRun) int { return b.at.Compare(a.at) })
	runs := make([]workflowRun, 0, len(found))
	for _, d := range found {
		runs = append(runs, d.run)
	}
	return runs, nil
}

// pushRunsOf is the push runs of the QA workflow on sha among runs, with their start times.
func pushRunsOf(runs []workflowRun, sha string) ([]datedRun, error) {
	var out []datedRun
	for _, r := range runs {
		if r.Event != "push" || r.HeadSHA != sha || (r.Path != QAWorkflow && !strings.HasPrefix(r.Path, QAWorkflow+"@")) {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("a run's created_at: %w", err)
		}
		out = append(out, datedRun{run: r, at: at})
	}
	return out, nil
}

// listPage is one page of the QA workflow's runs, newest first, and the endpoint it was asked at.
func (g *gate) listPage(ctx context.Context, repo string, page int) (runList, string, error) {
	ctx, cancel := context.WithTimeout(ctx, ghTimeout)
	defer cancel()
	endpoint := "repos/" + repo + "/actions/workflows/" + path.Base(QAWorkflow) + "/runs?per_page=" + strconv.Itoa(runsPage) + "&page=" + strconv.Itoa(page)
	res, err := g.env.Runner.Run(ctx, proc.Cmd{Argv: []string{"gh", "api", endpoint, "--jq", runsFilter}})
	switch {
	case err != nil:
		return runList{}, endpoint, fmt.Errorf("gh api %s: %w", endpoint, err)
	case res.TimedOut:
		return runList{}, endpoint, fmt.Errorf("gh api %s: no answer within %s", endpoint, ghTimeout)
	case res.Code != 0 || res.Leftover:
		return runList{}, endpoint, fmt.Errorf("gh api %s: exit %d: %s", endpoint, res.Code, strings.TrimSpace(res.Stderr))
	}
	var list runList
	if err := json.Unmarshal([]byte(res.Stdout), &list); err != nil {
		return runList{}, endpoint, fmt.Errorf("gh api %s: not a list of workflow runs: %w", endpoint, err)
	}
	if list.TotalCount == nil || len(list.Runs) > runsPage {
		return runList{}, endpoint, fmt.Errorf("gh api %s: not a page of workflow runs (no total_count, or more than %d runs)", endpoint, runsPage)
	}
	return list, endpoint, nil
}
