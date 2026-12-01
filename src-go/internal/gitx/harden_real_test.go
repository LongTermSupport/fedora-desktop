package gitx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// plantedCheckout is a real checkout whose own .git/config names programs, as a container that
// mounts it could write: an fsmonitor, a hooks directory with every hook this package's verbs
// could fire, and (with filter) a clean filter every file is given by .gitattributes. Each
// program appends its name to ran when git starts it.
func plantedCheckout(t *testing.T, filter bool) (g *Git, checkout, ran string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	g, checkout, ran = New(execx.OS{}), filepath.Join(root, "checkout"), filepath.Join(root, "ran")
	p := upstreamPair{g: g}
	p.git(t, root, "init", "--quiet", "--initial-branch", "main", checkout)
	p.commit(t, checkout, "first")
	program := func(name string) string {
		path := filepath.Join(root, name)
		body := "#!/bin/sh\necho " + name + " >>" + ran + "\nexit 1\n"
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	hooks := filepath.Join(root, "hooks")
	if err := os.Mkdir(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"pre-commit", "commit-msg", "post-commit", "post-merge", "post-checkout", "reference-transaction", "pre-auto-gc"} {
		if err := os.Rename(program(hook), filepath.Join(hooks, hook)); err != nil {
			t.Fatal(err)
		}
	}
	p.git(t, checkout, "config", "core.fsmonitor", program("fsmonitor"))
	p.git(t, checkout, "config", "core.hooksPath", hooks)
	if filter {
		p.git(t, checkout, "config", "filter.planted.clean", program("clean"))
		if err := os.WriteFile(filepath.Join(checkout, ".gitattributes"), []byte("* filter=planted\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return g, checkout, ran
}

func ranPrograms(t *testing.T, ran string) string {
	t.Helper()
	data, err := os.ReadFile(ran)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// Red on the unhardened package: git ran the checkout's fsmonitor and hooks for these verbs.
func TestRealGitRunsNoProgramTheCheckoutNames(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, false)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(checkout, "first"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ProjectHere(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ListFiles(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	if _, err := g.TrackedUnder(ctx, checkout, "."); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ChangedPaths(ctx, checkout); err != nil {
		t.Fatal(err)
	}
	dirty, err := g.Dirty(ctx, checkout)
	if err != nil || !dirty {
		t.Fatalf("dirty %v, %v", dirty, err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git's reads ran programs the checkout names: %q", got)
	}
	if err := g.SetLocalConfig(ctx, checkout, "user.name", "t"); err != nil {
		t.Fatal(err)
	}
	if err := g.SetLocalConfig(ctx, checkout, "user.email", "t@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := g.CommitAll(ctx, checkout, "second"); err != nil {
		t.Fatal(err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git ran programs the checkout names: %q", got)
	}
}

// A clean filter has a name of the checkout's choosing, so no override reaches it: the verbs
// that would run one refuse the checkout instead, and nothing runs.
func TestRealGitRefusesACheckoutFilter(t *testing.T) {
	g, checkout, ran := plantedCheckout(t, true)
	ctx := context.Background()
	if _, err := g.Dirty(ctx, checkout); err == nil || !strings.Contains(err.Error(), "filter.planted.clean") {
		t.Fatalf("status: %v", err)
	}
	if err := g.CommitAll(ctx, checkout, "second"); err == nil {
		t.Fatal("commit ran")
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("host git ran programs the checkout names: %q", got)
	}
}
