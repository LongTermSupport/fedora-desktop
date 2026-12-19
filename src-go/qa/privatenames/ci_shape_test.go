package privatenames

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// The term below is invented: this file is committed to a public repository.
const ciTerm = "quillworks-relay"

// gitEnv keeps the machine's git configuration out of the real-git runs.
var gitEnv = []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}

// ciRunner is a CI runner's world: real git, and no agent bus client installed (pingbus and
// teamchat cannot be started, as on a GitHub-hosted runner).
type ciRunner struct{}

func (ciRunner) Run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	if len(c.Argv) == 0 || c.Argv[0] != "git" {
		return proc.Result{}, exec.ErrNotFound
	}
	c.Env = append(c.Env, gitEnv...)
	return proc.OS{}.Run(ctx, c)
}

// ciCheckout is a real repository shaped as .github/workflows/private-names.yml leaves the
// runner's checkout: a pinned list ONLY, a symbolic link to a file outside the repository, no
// learned private-terms list, no bus client. It returns the root and the base and head of a
// commit that adds a file naming the term.
func ciCheckout(t *testing.T) (root, base, head string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "repo")
	secretDir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		res, err := proc.OS{}.Run(t.Context(), proc.Cmd{
			Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...),
			Dir:  root,
			Env:  gitEnv,
		})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %v: %v %s", args, err, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	git("init", "-q", "-b", "F44")
	writeFile(t, filepath.Join(root, "README"), "nothing private here\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	base = git("rev-parse", "HEAD")
	writeFile(t, filepath.Join(root, "docs", "notes.md"), "intro\nthe "+ciTerm+" seat is busy\n")
	git("add", "-A")
	git("commit", "-q", "-m", "add notes")
	head = git("rev-parse", "HEAD")

	list := filepath.Join(secretDir, "private-terms-pinned")
	if err := os.WriteFile(list, []byte(ciTerm+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(list, filepath.Join(root, ".git", PinnedName)); err != nil {
		t.Fatal(err)
	}
	return root, base, head
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func ciRun(root string, args ...string) (ExitCode, string) {
	out, errOut := new(bytes.Buffer), new(bytes.Buffer)
	code := Main(args, Env{
		Stdout: out, Stderr: errOut, Cwd: root, Run: ciRunner{},
		ReadFile:     os.ReadFile,
		ReplaceFile:  func(path string, data []byte) error { return os.WriteFile(path, data, 0o600) },
		CreateFile:   func(path string, data []byte) error { return os.WriteFile(path, data, 0o600) },
		EvalSymlinks: filepath.EvalSymlinks,
	})
	return code, out.String() + errOut.String()
}

// Actions logs are public (Q167 review): in the two modes CI runs, range and tree, a finding names
// the place and never the term, and the pinned list given as a symbolic link is read, not refused.
func TestCIModesFindAPinnedNameThroughALinkAndNeverPrintIt(t *testing.T) {
	root, base, head := ciCheckout(t)
	for name, args := range map[string][]string{
		"range": {"range", base + ".." + head},
		"tree":  {"tree", "HEAD"},
	} {
		code, text := ciRun(root, args...)
		if code != ExitFindings {
			t.Errorf("%s: exit %d, want %d: %s", name, code, ExitFindings, text)
		}
		if !strings.Contains(text, "0 learned, 1 pinned") {
			t.Errorf("%s: the linked pinned list was not read: %s", name, text)
		}
		if !strings.Contains(text, "PRIVATE-NAME") || !strings.Contains(text, "docs/notes.md") {
			t.Errorf("%s: the finding does not name its place: %s", name, text)
		}
		if strings.Contains(strings.ToLower(text), "quillworks") {
			t.Errorf("%s: the term was printed: %s", name, text)
		}
	}
}
