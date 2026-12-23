package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/branchhygiene"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/pushgate"
)

// realGit runs git for real, answers gh with no runs, and fails the test on any other command.
type realGit struct {
	t         *testing.T
	ranGitEnv []string
}

func (r *realGit) Run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	switch c.Argv[0] {
	case "git":
		c.Env = append(c.Env, r.ranGitEnv...)
		return proc.OS{}.Run(ctx, c)
	case "gh":
		return proc.Result{Stdout: `{"totalCount":0,"runs":[]}`}, nil
	default:
		r.t.Errorf("unexpected command %v", c.Argv)
		return proc.Result{Code: 1}, nil
	}
}

// published is a repository whose F44 holds the branch policy and the real qa.yml, then a
// commit changing these files on top; it answers the ref line pushing that commit to F44.
func published(t *testing.T, change map[string]string) (string, string) {
	t.Helper()
	data, err := os.ReadFile("../../../../" + pushgate.QAWorkflow)
	if err != nil {
		t.Fatal(err)
	}
	pol, err := os.ReadFile("../../../../" + branchhygiene.PolicyFile)
	if err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "F44")
	write(t, repo, map[string]string{pushgate.QAWorkflow: string(data), branchhygiene.PolicyFile: string(pol), "docs/old.md": "old\n", "main.go": "package main\n"})
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "published")
	base := git(t, repo, "rev-parse", "HEAD")
	write(t, repo, change)
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "work")
	head := git(t, repo, "rev-parse", "HEAD")
	return repo, "refs/heads/F44 " + head + " refs/heads/F44 " + base + "\n"
}

func write(t *testing.T, repo string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func gate(t *testing.T, repo, line string, runner *realGit) (pushgate.ExitCode, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := pushgate.Main(context.Background(), []string{"origin", "git@github.com:o/r.git"}, pushgate.Env{
		Stdin: strings.NewReader(line), Stdout: &out, Stderr: &errOut, Runner: runner, Cwd: repo,
		Getenv: func(string) string { return "" }, ReadFile: os.ReadFile,
	})
	return code, out.String() + errOut.String()
}
