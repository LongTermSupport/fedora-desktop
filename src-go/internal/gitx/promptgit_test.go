package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Red before PromptGit hardened the prompt's git: a status the shell prompt asks for in a
// checkout whose own config names an fsmonitor started that program on the host.
func TestPromptGitStartsNoProgramTheCheckoutNames(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	if err := os.WriteFile(filepath.Join(checkout, "first"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	res, err := g.PromptGit(ctx, checkout, "", []string{"--no-optional-locks", "status", "--untracked-files=normal", "--porcelain", "--branch"})
	if err != nil {
		t.Fatal(err)
	}
	if out := string(res.Stdout); !strings.Contains(out, "## main") || !strings.Contains(out, " M first") {
		t.Fatalf("status %q", out)
	}
	for _, args := range [][]string{
		{"rev-parse", "--show-toplevel"},
		{"rev-parse", "--git-dir"},
		{"remote"},
		{"rev-parse", "--git-path", "logs/refs/stash"},
		{"rev-parse", "--short", "HEAD"},
		{"describe", "--tags", "--exact-match"},
	} {
		// describe finds no tag and config no origin: git's own refusal, not a program.
		if _, err := g.PromptGit(ctx, checkout, "", args); err != nil && !refused(err) {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("the prompt's git started %q", got)
	}
}

func TestPromptGitPrintsTheTopFromBelow(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	below := filepath.Join(checkout, "below")
	if err := os.Mkdir(below, 0o700); err != nil {
		t.Fatal(err)
	}
	top, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.PromptGit(context.Background(), below, "", []string{"rev-parse", "--show-toplevel"})
	if err != nil || strings.TrimSpace(string(res.Stdout)) != top {
		t.Fatalf("top %q, %v", res.Stdout, err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("started %q", got)
	}
}

// A status in a checkout whose .gitattributes gives every file a filter the checkout's own config
// names is refused before git runs, so the clean filter never starts.
func TestPromptGitRefusesAFilterTheCheckoutNames(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, true)
	_, err := g.PromptGit(context.Background(), checkout, "", []string{"--no-optional-locks", "status", "--porcelain", "--branch"})
	if !errors.Is(err, ErrRepositoryProgram) || !PromptRefused(err) {
		t.Fatalf("err %v", err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("started %q", got)
	}
}

// A .git that is a link or a gitfile naming another repository is not read at all.
func TestPromptGitRefusesARedirectingDotGit(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	other := filepath.Join(filepath.Dir(checkout), "other.git")
	if err := os.Rename(filepath.Join(checkout, ".git"), other); err != nil {
		t.Fatal(err)
	}
	dotGit := filepath.Join(checkout, ".git")
	for name, plant := range map[string]func() error{
		"link":    func() error { return os.Symlink(other, dotGit) },
		"gitfile": func() error { return os.WriteFile(dotGit, []byte("gitdir: "+other+"\n"), 0o600) },
	} {
		if err := plant(); err != nil {
			t.Fatal(err)
		}
		_, err := g.PromptGit(context.Background(), checkout, "", []string{"rev-parse", "--show-toplevel"})
		if !errors.Is(err, ErrRepositoryRedirect) || !PromptRefused(err) {
			t.Fatalf("%s: err %v", name, err)
		}
		if err := os.Remove(dotGit); err != nil {
			t.Fatal(err)
		}
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("started %q", got)
	}
}

// Only the verbs (and flags) the prompt uses run; any other is refused before git starts.
func TestPromptGitRefusesOtherVerbs(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	for _, args := range [][]string{
		nil,
		{"commit", "-m", "x"},
		{"--no-optional-locks"},
		{"-c", "core.fsmonitor=x", "status"},
		{"config", "core.fsmonitor", "x"},
		{"config", "--get", "core.fsmonitor"},
		{"remote", "add", "x", "y"},
		{"fetch"},
		{"status", "--porcelain", "--ignored"},
		{"describe", "--dirty"},
		{"config", "--get", "remote.origin.url"},
		{"status", "--porcelain"},
		{"status", "--porcelain", "--branch", "--untracked-files=no", "--untracked-files=all"},
		{"status", "--porcelain", "--branch", "--ignore-submodules=none"},
		{"rev-parse", "--git-path", "../../x"},
		{"rev-parse", "--show-toplevel", "--git-dir"},
	} {
		if _, err := g.PromptGit(context.Background(), checkout, "", args); !errors.Is(err, ErrPromptVerb) {
			t.Fatalf("%v: err %v", args, err)
		}
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("started %q", got)
	}
}

// Review 5, S1: a prompt draw walks the git directory once (PromptWalked) and the draw's other
// gits skip the walk while the identity names the same directory. A link planted after the walk
// is the residual the walk already had; a .git put in place of the walked one is walked again.
func TestPromptGitWalksOncePerDraw(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	ctx := context.Background()
	walked, err := PromptWalked(checkout)
	if err != nil || walked == "" {
		t.Fatalf("walked %q, %v", walked, err)
	}
	link := filepath.Join(checkout, ".git", "planted")
	if err := os.Symlink(os.DevNull, link); err != nil {
		t.Fatal(err)
	}
	args := []string{"rev-parse", "--show-toplevel"}
	if _, err := g.PromptGit(ctx, checkout, walked, args); err != nil {
		t.Fatalf("the walked directory was walked again: %v", err)
	}
	for name, token := range map[string]string{"no token": "", "another directory": walked + "x"} {
		if _, err := g.PromptGit(ctx, checkout, token, args); !errors.Is(err, ErrRepositoryRedirect) {
			t.Fatalf("%s: err %v", name, err)
		}
	}
	dotGit := filepath.Join(checkout, ".git")
	moved := filepath.Join(filepath.Dir(checkout), "moved.git")
	if err := os.Rename(dotGit, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dotGit, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(os.DevNull, filepath.Join(dotGit, "planted")); err != nil {
		t.Fatal(err)
	}
	if _, err := g.PromptGit(ctx, checkout, walked, args); !errors.Is(err, ErrRepositoryRedirect) {
		t.Fatalf("a new .git in the walked one's place was not walked: %v", err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("started %q", got)
	}
}

func TestPromptWalkedOutsideARepositoryIsEmpty(t *testing.T) {
	walked, err := PromptWalked(t.TempDir())
	if err != nil || walked != "" {
		t.Fatalf("walked %q, %v", walked, err)
	}
}

// The prompt's questions about where the repository is are answered from the repository gitx
// found and pinned, never by git told a --git-dir (Plan 00266 review 5): the answer is the one
// real git, finding the repository itself, gives for a normal checkout, from its top and from
// below it; a .git that redirects is refused as every prompt git is.
func TestPromptGitAnswersWhereTheRepositoryIs(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	below := filepath.Join(checkout, "below")
	if err := os.Mkdir(below, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{checkout, below} {
		for query, real := range map[string]string{
			"--git-dir":        "--absolute-git-dir",
			"--git-common-dir": "--absolute-git-dir",
			"--show-toplevel":  "--show-toplevel",
		} {
			res, err := g.PromptGit(context.Background(), dir, "", []string{"rev-parse", query})
			if err != nil {
				t.Fatalf("%s in %s: %v", query, dir, err)
			}
			want := string(gitOut(t, dir, "rev-parse", real))
			if string(res.Stdout) != want {
				t.Errorf("%s in %s: %q, real git %q", query, dir, res.Stdout, want)
			}
		}
	}
	other := filepath.Join(filepath.Dir(checkout), "other.git")
	if err := os.Rename(filepath.Join(checkout, ".git"), other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(checkout, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := g.PromptGit(context.Background(), checkout, "", []string{"rev-parse", "--git-dir"}); !PromptRefused(err) {
		t.Fatalf("a redirecting .git: %v", err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("started %q", got)
	}
}
