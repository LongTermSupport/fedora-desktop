package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/unsigned"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, exitCannotRun)
}

func git(t *testing.T, dir string, sign bool, args ...string) string {
	t.Helper()
	env := []string{
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false",
	}
	if sign {
		key := filepath.Join(t.TempDir(), "key")
		if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: []string{"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key}}); err != nil || res.Code != 0 {
			t.Fatalf("ssh-keygen: %v %s", err, res.Stderr)
		}
		env = append(env[:len(env)-2], "GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=true",
			"GIT_CONFIG_KEY_1=gpg.format", "GIT_CONFIG_VALUE_1=ssh", "GIT_CONFIG_KEY_2=user.signingkey", "GIT_CONFIG_VALUE_2="+key)
	}
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: append([]string{"git", "-C", dir}, args...), Env: env})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v %d\n%s", args, err, res.Code, res.Stderr)
	}
	return strings.TrimSpace(res.Stdout)
}

func gateIn(repo string, args ...string) (int, string) {
	var out, errOut bytes.Buffer
	code := runIn(args, &out, &errOut, repo)
	return code, out.String() + errOut.String()
}

// CI's base job runs this on a ci/ branch: a branch whose commits all carry a signature passes,
// one with an unsigned commit fails naming it and the fix, so CI stops before its hour of work.
func TestTheRangeOfACIBranchIsJudgedForSignatures(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, true, "init", "-q", "-b", "F44")
	git(t, repo, true, "commit", "-q", "--allow-empty", "-m", "published")
	base := git(t, repo, true, "rev-parse", "HEAD")
	git(t, repo, true, "commit", "-q", "--allow-empty", "-m", "signed work")
	signed := git(t, repo, true, "rev-parse", "HEAD")

	if code, text := gateIn(repo, "--head", signed, "--base", base); code != 0 {
		t.Fatalf("signed: exit %d: %s", code, text)
	}
	git(t, repo, false, "commit", "-q", "--allow-empty", "-m", "forgot to sign")
	bare := git(t, repo, false, "rev-parse", "HEAD")
	code, text := gateIn(repo, "--head", bare, "--base", base)
	if code != 1 || !strings.Contains(text, unsigned.RuleID) || !strings.Contains(text, bare[:12]) || !strings.Contains(text, "git rebase --rebase-merges -S "+base) {
		t.Fatalf("unsigned: exit %d: %s", code, text)
	}
	if strings.Contains(text, signed[:12]) {
		t.Fatalf("names the signed commit: %s", text)
	}
}

func TestBadUsageAndAnUnreadableRangeCannotBeJudged(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, false, "init", "-q", "-b", "F44")
	for _, args := range [][]string{{}, {"--head", "abc"}, {"--base", "abc"}, {"--head", "abc", "--base", "def"}, {"--head"}, {"--nope"}} {
		if code, text := gateIn(repo, args...); code != exitCannotRun || !strings.Contains(text, "qa-unsigned-commits") {
			t.Errorf("%v: exit %d: %s", args, code, text)
		}
	}
}

func TestHelpPrintsTheUsage(t *testing.T) {
	code, text := gateIn(t.TempDir(), "--help")
	if code != 0 || !strings.Contains(text, "--head") || !strings.Contains(text, unsigned.RuleID) {
		t.Fatalf("exit %d: %s", code, text)
	}
}
