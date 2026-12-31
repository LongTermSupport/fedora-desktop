// Package gitx answers the questions the tools ask git: is this directory a work tree, where
// is its top, what is origin, which files does it know, and what did a file hold at a ref.
// Each runs in a given directory through execx; it is the one package that runs git, and every
// git it starts is built by command (harden.go), so no checkout's own config starts a program.
package gitx

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// gitProgram is the one program this package runs.
const gitProgram = "git"

// Git runs git through a Runner.
type Git struct {
	runner execx.Runner
	// localRemotes lets a test's repositories reach each other by path; New never sets it.
	localRemotes bool
	// trustedFile is the host's trusted-remotes list; "" is no list, an empty one.
	trustedFile string
	// own is the repositories (org/name) the host's logins reach over ssh with no list.
	own []string
}

// Option configures a Git made by New.
type Option func(*Git)

// OwnRepositories names the caller's own repositories, each org/name, whose ssh remote on
// github.com or on a host that starts with github.com- (one ssh-config convention for a
// per-account alias, github.com-<alias>) is trusted with no trusted-remotes list.
func OwnRepositories(repos ...string) Option {
	return func(g *Git) { g.own = repos }
}

// TrustedRemotes sets the file holding the host's trusted-remotes list, one remote per line. A
// missing file is an empty list.
func TrustedRemotes(path string) Option {
	return func(g *Git) { g.trustedFile = path }
}

// New returns a Git over the given Runner. With no TrustedRemotes option no list is read and the
// host's logins reach only the OwnRepositories.
func New(r execx.Runner, opts ...Option) *Git {
	g := &Git{runner: r}
	for _, opt := range opts {
		opt(g)
	}
	return g
}

// refused reports whether err is git running and ending itself with a non-zero status, as
// opposed to git being unable to start at all, or a signal ending it before it answered.
func refused(err error) bool {
	return execx.ExitedNonZero(err)
}

// configNotSet is git config --get's exit status for a key with no value.
const configNotSet = 1

// notARepository is the start of git's own refusal for a directory in no repository. Git
// translates it, so the probe runs with LC_ALL=C.
const notARepository = "fatal: not a git repository"

// ProjectHere reports whether dir is inside a git work tree. Only git's own "not a git
// repository" refusal is false; any other refusal (a repository owned by another user, a
// corrupt one) or git being unrunnable is an error carrying git's words.
func (g *Git) ProjectHere(ctx context.Context, dir string) (bool, error) {
	r, err := within(dir)
	if err != nil {
		return false, err
	}
	c := command(r, untrusted, "rev-parse", "--is-inside-work-tree")
	c.Env = append(c.Env, "LC_ALL=C")
	res, err := g.runner.Run(ctx, c)
	if err != nil {
		if exitErr, ok := errors.AsType[*execx.ExitError](err); ok && exitErr.Signal == 0 &&
			strings.HasPrefix(strings.TrimSpace(exitErr.Stderr), notARepository) {
			return false, nil
		}
		return false, fmt.Errorf("git %s: %w", strings.Join(c.Args, " "), err)
	}
	return strings.TrimSpace(string(res.Stdout)) == "true", nil
}

// TopLevel is the root of the work tree containing dir.
func (g *Git) TopLevel(ctx context.Context, dir string) (string, error) {
	res, err := g.run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// statusNoSuchRemote is the status "git remote get-url" ends with for a remote that does not
// exist; git ends with others for a repository it will not read or a bad argument.
const statusNoSuchRemote = 2

// RemoteURL is origin's URL, or "" when the repository has no origin: git's own status for a
// remote that does not exist. Any other refusal, or a signal, is the error it is. Reducing the URL
// to owner/repo is the caller's job.
func (g *Git) RemoteURL(ctx context.Context, dir string) (string, error) {
	res, err := g.run(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		if exitErr, ok := errors.AsType[*execx.ExitError](err); ok && exitErr.Signal == 0 && exitErr.Code == statusNoSuchRemote {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// ListFiles is the files git knows in the work tree at dir: tracked, plus untracked and not
// ignored, each once.
func (g *Git) ListFiles(ctx context.Context, dir string) ([]string, error) {
	res, err := g.run(ctx, dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for p := range strings.SplitSeq(string(res.Stdout), "\x00") {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

// TrackedUnder is the tracked files at or under path in the work tree at dir, as git names
// them (relative to dir, unquoted); a git that cannot answer, or that says anything on stderr
// while it does, is an error, never "none".
func (g *Git) TrackedUnder(ctx context.Context, dir, path string) ([]string, error) {
	res, err := g.run(ctx, dir, "ls-files", "-z", "--", path)
	if err != nil {
		return nil, err
	}
	if len(res.Stderr) > 0 {
		return nil, fmt.Errorf("git ls-files wrote to stderr: %s", strings.TrimSpace(string(res.Stderr)))
	}
	var out []string
	for p := range strings.SplitSeq(string(res.Stdout), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// FileAtRef is the text of path as committed at ref, and whether ref has it at all. A ref that
// does not resolve is an error: a typo must not read as "nothing to compare with".
func (g *Git) FileAtRef(ctx context.Context, dir, ref, path string) (string, bool, error) {
	if _, err := g.run(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return "", false, fmt.Errorf("ref %q does not resolve to a commit: %w", ref, err)
	}
	listed, err := g.run(ctx, dir, "ls-tree", "--name-only", ref, "--", path)
	if err != nil {
		return "", false, err
	}
	if strings.TrimSpace(string(listed.Stdout)) == "" {
		return "", false, nil
	}
	shown, err := g.run(ctx, dir, "show", ref+":"+path)
	if err != nil {
		return "", false, err
	}
	return string(shown.Stdout), true, nil
}

// RemoteBranchTip is the commit refs/heads/<branch> points at on the remote at url, read from
// `git ls-remote`. Anything but exactly one full sha is an error: nothing is guessed.
func (g *Git) RemoteBranchTip(ctx context.Context, url, branch string) (string, error) {
	ref := "refs/heads/" + branch
	t, err := g.checkedRemote(ctx, nowhere, url)
	if err != nil {
		return "", err
	}
	res, err := g.runCmd(ctx, command(nowhere, t, "ls-remote", uploadPackArg, url, ref))
	if err != nil {
		return "", err
	}
	found := lines(res.Stdout)
	if len(found) == 1 {
		if sha, name, ok := strings.Cut(found[0], "\t"); ok && name == ref && fullSHA(sha) {
			return sha, nil
		}
	}
	return "", fmt.Errorf("%s gave no single commit for %s (git ls-remote printed %d line(s))", url, ref, len(found))
}

func fullSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func lines(b []byte) []string {
	var out []string
	for l := range strings.SplitSeq(string(b), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// run runs a verb that starts no program in the repository holding dir.
func (g *Git) run(ctx context.Context, dir string, args ...string) (execx.Result, error) {
	r, err := within(dir)
	if err != nil {
		return execx.Result{}, err
	}
	return g.runIn(ctx, r, args...)
}

// runIn is run in a repository already found.
func (g *Git) runIn(ctx context.Context, r repo, args ...string) (execx.Result, error) {
	return g.runCmd(ctx, command(r, untrusted, args...))
}
