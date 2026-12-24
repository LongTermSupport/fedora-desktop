package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/pushgate"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the verdict, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(pushgate.ExitCannotRun))
}

var gitEnv = []string{
	"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
}

// signingEnv makes git sign every commit with a throwaway SSH key, as F44's rule requires of every
// commit a push adds (rule unsigned-commit-at-push): a test's commits must pass that check to
// reach the verdicts these tests are about.
func signingEnv(t *testing.T) []string {
	t.Helper()
	key := filepath.Join(t.TempDir(), "key")
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key}})
	if err != nil || res.Code != 0 {
		t.Fatalf("ssh-keygen: %v %d\n%s", err, res.Code, res.Stderr)
	}
	return []string{
		"GIT_CONFIG_COUNT=3",
		"GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=true",
		"GIT_CONFIG_KEY_1=gpg.format", "GIT_CONFIG_VALUE_1=ssh",
		"GIT_CONFIG_KEY_2=user.signingkey", "GIT_CONFIG_VALUE_2=" + key,
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	env := append(slices.Clone(gitEnv), signingEnv(t)...)
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: append([]string{"git", "-C", dir}, args...), Env: env})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v %d\n%s", args, err, res.Code, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

// noRuns is GitHub through gh with no run of any commit; it records what gh was asked. git
// knows no commit, so the gate cannot read the range and asks CI.
type noRuns struct {
	asked []string
	// firstParent is the first parent every pushed commit is answered to have: a merge on the
	// line's old tip, which the gate requires of a protected line's move.
	firstParent string
}

func (n *noRuns) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	if strings.Join(c.Argv, " ") == "git rev-parse --show-toplevel" {
		return proc.Result{Stdout: c.Dir + "\n"}, nil
	}
	if len(c.Argv) == 6 && c.Argv[0] == "git" && c.Argv[1] == "rev-list" && c.Argv[2] == "--parents" {
		return proc.Result{Stdout: c.Argv[5] + " " + n.firstParent + " " + n.firstParent + "\n"}, nil
	}
	if len(c.Argv) > 1 && c.Argv[0] == "git" && (c.Argv[1] == "for-each-ref" || c.Argv[1] == "rev-list") {
		return proc.Result{}, nil // no line tip known, and no commit without a signature
	}
	if c.Argv[0] != "gh" {
		return proc.Result{Code: 128, Stderr: "fatal: not a git repository"}, nil
	}
	n.asked = append(n.asked, strings.Join(c.Argv, " "))
	return proc.Result{Stdout: `{"totalCount":0,"runs":[]}`}, nil
}

// The flow's last push, a commit already on the remote's ci/ branch pushed to F44, reaches the
// gate as a ref line that moves F44, and the gate asks CI about it although the remote holds
// every commit of it.
func TestACommitAlreadyOnACIBranchIsStillJudgedForF44(t *testing.T) {
	scripts := hookUnderTest(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, t.TempDir(), "init", "-q", "--bare", remote)
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "F44")
	git(t, repo, "remote", "add", "origin", remote)
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "published")
	git(t, repo, "push", "-q", "origin", "F44")
	published := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "switch", "-q", "-c", "side")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "work")
	git(t, repo, "switch", "-q", "F44")
	// F44 takes work only as a merge commit on its tip (rule protected-move-not-merge-commit).
	git(t, repo, "merge", "-q", "--no-ff", "-m", "merge work", "side")
	work := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "config", "core.hooksPath", filepath.Join(scripts, "git-hooks"))
	git(t, repo, "push", "-q", "origin", published+":refs/heads/ci/topic")
	git(t, repo, "push", "-q", "origin", "HEAD:refs/heads/ci/topic")
	git(t, repo, "push", "-q", "origin", work+":F44")
	line := read(t, filepath.Join(scripts, "qa-push-gate.stdin"))
	if want := work + " refs/heads/F44 " + published + "\n"; !strings.HasSuffix(line, want) {
		t.Fatalf("the F44 push reached the gate as %q, want a line ending %q", line, want)
	}
	gh := &noRuns{firstParent: published}
	var out, errOut bytes.Buffer
	code := pushgate.Main(context.Background(), []string{"origin", "git@github.com:o/r.git"}, pushgate.Env{
		Stdin: strings.NewReader(line), Stdout: &out, Stderr: &errOut, Runner: gh, Cwd: "../../../..",
		Getenv: func(string) string { return "" }, ReadFile: os.ReadFile,
	})
	// GitHub is asked for the workflow's unfiltered listing (issue #491), and the refusal names
	// the work commit, the one judged.
	if code != pushgate.ExitRefused || len(gh.asked) != 1 || !strings.Contains(gh.asked[0], "actions/workflows/qa.yml/runs?per_page=100&page=1") ||
		!strings.Contains(errOut.String(), "no QA run on GitHub for "+work[:12]) {
		t.Fatalf("exit %d, asked %v: %s%s", code, gh.asked, out.String(), errOut.String())
	}
}
