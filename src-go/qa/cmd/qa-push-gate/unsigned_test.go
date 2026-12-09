package main

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/unsigned"
)

// commitUnsigned adds a commit with signing off, as a clone whose git config does not sign does.
func commitUnsigned(t *testing.T, repo string) string {
	t.Helper()
	env := append(append([]string{}, gitEnv...), "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false")
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "-C", repo, "commit", "-q", "--allow-empty", "-m", "forgot to sign"}, Env: env})
	if err != nil || res.Code != 0 {
		t.Fatalf("git commit: %v %d\n%s", err, res.Code, res.Stderr)
	}
	return git(t, repo, "rev-parse", "HEAD")
}

// Real git over a real history: the signed commits of a ci/ branch pass the signature check, and
// one commit with no signature is refused by name, with git's own record of it as the judge.
func TestARealUnsignedCommitIsRefusedAtTheCIPushAndSignedOnesPass(t *testing.T) {
	repo, line := published(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	f := strings.Fields(line)
	head, base := f[1], f[3]
	ciLine := "refs/heads/F44 " + head + " refs/heads/ci/topic " + base + "\n"

	if code, text := gate(t, repo, ciLine, &realGit{t: t, ranGitEnv: gitEnv}); code != 0 {
		t.Fatalf("signed commits: exit %d: %s", code, text)
	}

	bare := commitUnsigned(t, repo)
	code, text := gate(t, repo, "refs/heads/F44 "+bare+" refs/heads/ci/topic "+base+"\n", &realGit{t: t, ranGitEnv: gitEnv})
	if code != 1 || !strings.Contains(text, unsigned.RuleID) || !strings.Contains(text, bare[:12]) || !strings.Contains(text, "forgot to sign") {
		t.Fatalf("unsigned commit: exit %d: %s", code, text)
	}
	if strings.Contains(text, head[:12]) {
		t.Fatalf("names the signed commit %s: %s", head[:12], text)
	}
}
