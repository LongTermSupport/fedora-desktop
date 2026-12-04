// Package ciscope decides how much QA a CI run of .github/workflows/qa.yml does (issues #245
// and #552: QA proves that the changes are safe, and the full suite runs only where it matters).
// A protected branch moves only to a commit qa.yml passed on a push (rule
// push-without-qa-verdict, src-go/qa/pushgate), so the run on a ci/ branch is the gate, and the
// protected branch's own push judges again only what the push changed.
//
// The answer is three lines on stdout, in the form a workflow appends to $GITHUB_OUTPUT:
// mode=full|diff, line=<the protected line judged against, or empty> and base=<the diff base, or
// empty>. The reason is one line on stderr.
//
//   - C1 a tag push is mode full; git is not asked.
//   - C2 a push to a protected branch (exempt in scripts/branch-policy.toml) is mode diff, line
//     that branch, base the head before the push (--before): the commit was judged on its ci/
//     branch, and this run judges the range the push moved the line over.
//   - C2a such a push whose head before cannot be had (no --before, a new branch's zero id, a
//     commit the checkout lacks, one HEAD does not contain after a force-push) is mode full.
//   - C2b such a push that changes a file FullPathsFile names (what judges everything: the
//     workflows, the QA tools and their data, the toolchain and dependency pins) is mode full,
//     and the reason names the file. A missing, empty or unreadable list cannot judge (exit 2).
//   - C3 a push to a release-<version> branch, which the release workflow cuts and whose run its
//     tag job reads, is mode full.
//   - C13 a manual run (workflow_dispatch) is mode full; git is not asked.
//   - C4 a push to any other branch is mode diff against the tip of the protected line it is
//     built on: the default branch when the branch contains its tip on origin,
//   - C5 else the one other protected line whose tip it contains (F43, F44-arm; a line absent
//     from origin is no candidate).
//   - C6 a branch that contains no line's tip is refused (exit 1): its base is stale, and a diff
//     against it would judge changes that line already has. The refusal names the lines.
//   - C7 a branch that contains two or more lines' tips, none the default, is refused: no one
//     line is the base.
//   - C8 a pull request is mode diff against its base branch's tip on origin;
//   - C8a the release pull request (--pr-head a release-<version> branch) is mode full; git is
//     not asked.
//   - C9 one whose base is not on origin cannot be judged (exit 2).
//   - C10 git failing, and C11 an unreadable policy, cannot be judged (exit 2); nothing is
//     printed on stdout, so no scope reaches the workflow.
//   - C12 bad usage is exit 2 with the usage on stderr; --help prints it on stdout, exit 0.
package ciscope

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/pushgate"
)

// ExitCode is the command's status.
type ExitCode int

// 0 a scope was decided, 1 the branch is refused, 2 the command could not judge.
const (
	ExitOK        ExitCode = 0
	ExitRefused   ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// gitTimeout bounds one git question.
const gitTimeout = time.Minute

// ReleasePrefix starts the branch the release workflow pushes for a release
// (.github/workflows/release.yml); the toolchain tests hold the two equal.
const ReleasePrefix = "release-"

// FullPathsFile lists, one GitHub filter glob a line (read by pushgate.CompileGlob; # starts a
// comment), the files whose change makes a protected push run the full suite (C2b).
const FullPathsFile = "scripts/qa-ci-full-paths.txt"

const (
	eventPush        = "push"
	eventPullRequest = "pull_request"
	eventDispatch    = "workflow_dispatch"
	modeFull         = "full"
	modeDiff         = "diff"
)

// commitID is a commit id as git prints it, abbreviated or whole.
var commitID = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

const usageText = `usage: qa-ci-scope --event push|pull_request|workflow_dispatch --ref REF --default BRANCH
                   [--pr-base BRANCH [--pr-head BRANCH]] [--before SHA]

How much QA a CI run of .github/workflows/qa.yml does (CLAUDE/QA.md#push-without-qa-verdict).
Prints mode=full|diff, line=<protected line> and base=<the diff base> for $GITHUB_OUTPUT.

  a tag, a release-<version> branch, the release pull request (--pr-head release-<version>) or a
      manual run (workflow_dispatch): mode=full (qa-all.bash)
  a protected branch (exempt in scripts/branch-policy.toml), pushed from --before: mode=diff
      against --before; mode=full when --before cannot be had (a new branch, a force-push) or
      the push changes a file ` + FullPathsFile + ` names
  any other branch: mode=diff (qa-changed.bash --base <base>) against the tip of the protected
      line it contains: the default branch, else the one other line; none or several is refused
  a pull request (--pr-base its base branch): mode=diff against that branch's tip

Exit codes: 0 decided, 1 the branch contains no single protected line's tip, 2 could not judge.
`

// Env is what the command touches: the streams, git, the checkout and its policy file.
type Env struct {
	Stdout, Stderr io.Writer
	Runner         proc.Runner
	Cwd            string
	ReadFile       func(path string) ([]byte, error)
}

type options struct {
	event, ref, defaultBranch, prBase, prHead, before string
	help                                              bool
}

// scope is the decision.
type scope struct {
	mode, line, base, reason string
}

// refusal is a branch refused; any other error is a run that cannot judge.
type refusal struct{ msg string }

func (r *refusal) Error() string { return r.msg }

// Main decides the scope of one CI run.
func Main(ctx context.Context, args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	code := decideAndPrint(ctx, args, env, out, errOut)
	return emit.Finish(out, errOut, code, ExitCannotRun)
}

func decideAndPrint(ctx context.Context, args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	opts, err := parseArgs(args)
	if err != nil {
		errOut.Line("ERROR: qa-ci-scope: " + err.Error())
		errOut.Block(usageText)
		return ExitCannotRun
	}
	if opts.help {
		out.Block(usageText)
		return ExitOK
	}
	s, err := decide(ctx, opts, env)
	if refused, ok := errors.AsType[*refusal](err); ok {
		errOut.Line("✗ qa-ci-scope: " + refused.msg)
		return ExitRefused
	}
	if err != nil {
		errOut.Line("ERROR: qa-ci-scope: " + err.Error())
		return ExitCannotRun
	}
	errOut.Line("qa-ci-scope: " + s.reason)
	out.Line("mode=" + s.mode)
	out.Line("line=" + s.line)
	out.Line("base=" + s.base)
	return ExitOK
}

func parseArgs(args []string) (options, error) {
	var o options
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		return options{help: true}, nil
	}
	values := map[string]*string{"--event": &o.event, "--ref": &o.ref, "--default": &o.defaultBranch, "--pr-base": &o.prBase, "--pr-head": &o.prHead, "--before": &o.before}
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		target, ok := values[args[i]]
		switch {
		case !ok:
			return o, fmt.Errorf("unknown argument %q", args[i])
		case seen[args[i]]:
			return o, fmt.Errorf("%s given twice", args[i])
		case i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-"):
			return o, fmt.Errorf("%s needs a value", args[i])
		}
		seen[args[i]] = true
		*target = args[i+1]
	}
	return o, o.validate()
}

func (o options) validate() error {
	switch {
	case o.event == "" || o.ref == "" || o.defaultBranch == "":
		return errors.New("--event, --ref and --default are required")
	case o.event == eventPullRequest && o.prBase == "":
		return errors.New("a pull_request needs --pr-base")
	case o.event != eventPullRequest && (o.prBase != "" || o.prHead != ""):
		return errors.New("--pr-base and --pr-head are for a pull_request only")
	case o.event != eventPush && o.before != "":
		return errors.New("--before is for a push only")
	case o.before != "" && !commitID.MatchString(o.before):
		return fmt.Errorf("--before %q is not a commit id", o.before)
	case o.event != eventPush && o.event != eventPullRequest && o.event != eventDispatch:
		return fmt.Errorf("--event %q is none of push, pull_request and workflow_dispatch", o.event)
	case !strings.HasPrefix(o.ref, "refs/"):
		return fmt.Errorf("--ref %q is not a full ref (refs/...)", o.ref)
	}
	return nil
}

func decide(ctx context.Context, o options, env Env) (scope, error) {
	if o.event == eventPullRequest {
		if strings.HasPrefix(o.prHead, ReleasePrefix) {
			return scope{mode: modeFull, reason: "the release pull request from " + o.prHead + ": the full suite"}, nil
		}
		tip, found, err := lineTip(ctx, env, o.prBase)
		switch {
		case err != nil:
			return scope{}, err
		case !found:
			return scope{}, fmt.Errorf("the pull request's base %s is not on origin", o.prBase)
		}
		return scope{mode: modeDiff, line: o.prBase, base: tip, reason: "a pull request into " + o.prBase + ": diff mode against its tip " + tip}, nil
	}
	if o.event == eventDispatch {
		return scope{mode: modeFull, reason: "a manual run: the full suite"}, nil
	}
	if strings.HasPrefix(o.ref, "refs/tags/") {
		return scope{mode: modeFull, reason: "a tag: the full suite"}, nil
	}
	branch, ok := strings.CutPrefix(o.ref, "refs/heads/")
	if !ok {
		return scope{}, fmt.Errorf("--ref %q is neither a branch nor a tag", o.ref)
	}
	pol, err := branchhygiene.ReadPolicy(env.ReadFile, env.Cwd)
	if err != nil {
		return scope{}, err
	}
	switch {
	case slices.Contains(pol.Exempt, branch):
		return protectedPush(ctx, env, branch, o.before)
	case strings.HasPrefix(branch, ReleasePrefix):
		return scope{mode: modeFull, reason: branch + " is a release branch: the full suite"}, nil
	}
	return workBranch(ctx, env, branch, o.defaultBranch, pol.Exempt)
}

// protectedPush is the scope of a push to the protected line branch from the commit before
// (C2, C2a, C2b).
func protectedPush(ctx context.Context, env Env, branch, before string) (scope, error) {
	full := func(why string) scope {
		return scope{mode: modeFull, line: branch, reason: branch + " is protected and " + why + ": the full suite"}
	}
	if before == "" || strings.Trim(before, "0") == "" {
		return full("the push names no head before it (a new branch)"), nil
	}
	res, err := git(ctx, env, "rev-parse", "--verify", "--quiet", before+"^{commit}")
	switch {
	case err != nil:
		return scope{}, err
	case res.Code == 1 && strings.TrimSpace(res.Stdout) == "":
		return full("the head before the push, " + before + ", is not in this checkout"), nil
	case res.Code != 0:
		return scope{}, fmt.Errorf("git rev-parse %s: exit %d: %s", before, res.Code, strings.TrimSpace(res.Stderr))
	}
	in, err := containsCommit(ctx, env, before)
	if err != nil {
		return scope{}, err
	}
	if !in {
		return full("HEAD does not contain the head before the push, " + before + " (a force-push)"), nil
	}
	patterns, err := readFullPaths(env)
	if err != nil {
		return scope{}, err
	}
	res, err = git(ctx, env, "diff", "--name-only", "--no-renames", "-z", before, "HEAD")
	switch {
	case err != nil:
		return scope{}, err
	case res.Code != 0:
		return scope{}, fmt.Errorf("git diff %s HEAD: exit %d: %s", before, res.Code, strings.TrimSpace(res.Stderr))
	}
	for file := range strings.SplitSeq(res.Stdout, "\x00") {
		if file != "" && slices.ContainsFunc(patterns, func(p *regexp.Regexp) bool { return p.MatchString(file) }) {
			return full("the push changes " + file + ", which " + FullPathsFile + " names"), nil
		}
	}
	return scope{mode: modeDiff, line: branch, base: before, reason: branch + " is protected: diff mode against the head before the push, " + before}, nil
}

// readFullPaths is FullPathsFile's patterns; a missing or empty list, or a pattern the matcher
// cannot read, is an error.
func readFullPaths(env Env) ([]*regexp.Regexp, error) {
	data, err := env.ReadFile(filepath.Join(env.Cwd, FullPathsFile))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", FullPathsFile, err)
	}
	var patterns []*regexp.Regexp
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "!") {
			return nil, fmt.Errorf("%s line %d: a ! pattern is not read here", FullPathsFile, i+1)
		}
		re, err := pushgate.CompileGlob(line)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", FullPathsFile, i+1, err)
		}
		patterns = append(patterns, re)
	}
	if len(patterns) == 0 {
		return nil, fmt.Errorf("%s names no path", FullPathsFile)
	}
	return patterns, nil
}

// workBranch is the diff scope of a work branch: the protected line whose tip it contains.
func workBranch(ctx context.Context, env Env, branch, defaultBranch string, lines []string) (scope, error) {
	ordered := append([]string{defaultBranch}, slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return l == defaultBranch })...)
	var contained []string
	tips := map[string]string{}
	for _, line := range ordered {
		tip, found, err := lineTip(ctx, env, line)
		if err != nil {
			return scope{}, err
		}
		if !found {
			continue
		}
		in, err := containsCommit(ctx, env, tip)
		if err != nil {
			return scope{}, err
		}
		if !in {
			continue
		}
		if line == defaultBranch {
			return diffScope(branch, line, tip), nil
		}
		contained = append(contained, line)
		tips[line] = tip
	}
	switch len(contained) {
	case 1:
		return diffScope(branch, contained[0], tips[contained[0]]), nil
	case 0:
		return scope{}, &refusal{msg: branch + " contains the tip of no protected line on origin (" + strings.Join(ordered, " ") +
			"): merge " + defaultBranch + " (or the line it targets) into it and push again; a diff against a stale base judges changes the line already has"}
	}
	return scope{}, &refusal{msg: branch + " contains the tips of " + strings.Join(contained, " ") +
		", none of them " + defaultBranch + ", so no one line is its base: build it on one line"}
}

func diffScope(branch, line, tip string) scope {
	return scope{mode: modeDiff, line: line, base: tip, reason: branch + " is built on " + line + ": diff mode against its tip " + tip}
}

// lineTip is the commit origin/<line> names, and whether it exists.
func lineTip(ctx context.Context, env Env, line string) (string, bool, error) {
	res, err := git(ctx, env, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+line+"^{commit}")
	switch {
	case err != nil:
		return "", false, err
	case res.Code == 1 && strings.TrimSpace(res.Stdout) == "":
		return "", false, nil
	case res.Code != 0:
		return "", false, fmt.Errorf("git rev-parse origin/%s: exit %d: %s", line, res.Code, strings.TrimSpace(res.Stderr))
	}
	tip := strings.TrimSpace(res.Stdout)
	if tip == "" {
		return "", false, fmt.Errorf("git rev-parse origin/%s printed no commit", line)
	}
	return tip, true, nil
}

// containsCommit is whether HEAD contains sha.
func containsCommit(ctx context.Context, env Env, sha string) (bool, error) {
	res, err := git(ctx, env, "merge-base", "--is-ancestor", sha, "HEAD")
	switch {
	case err != nil:
		return false, err
	case res.Code == 0:
		return true, nil
	case res.Code == 1:
		return false, nil
	}
	return false, fmt.Errorf("git merge-base --is-ancestor %s HEAD: exit %d: %s", sha, res.Code, strings.TrimSpace(res.Stderr))
}

func git(ctx context.Context, env Env, args ...string) (proc.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	res, err := env.Runner.Run(ctx, proc.Cmd{Argv: append([]string{"git"}, args...), Dir: env.Cwd})
	switch {
	case err != nil:
		return res, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	case res.TimedOut:
		return res, fmt.Errorf("git %s: no answer within %s", strings.Join(args, " "), gitTimeout)
	case res.Leftover:
		return res, fmt.Errorf("git %s: left a child running", strings.Join(args, " "))
	}
	return res, nil
}
