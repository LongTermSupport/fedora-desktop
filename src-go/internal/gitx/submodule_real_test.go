package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// submoduleScene is plantedCheckout with a populated submodule at sub, as a container that
// mounts the checkout could plant (Plan 00266 review 5, B1): the outer index holds a gitlink, and
// sub/.git is a repository whose own config names a clean filter that sub/.gitattributes gives
// every file, with one tracked file stat-dirty so a status must run the filter to judge it. The
// outer repository's own config names no filter, so checked passes it. The filter appends
// "subclean" to ran.
func submoduleScene(t *testing.T) (g *Git, checkout, ran string) {
	t.Helper()
	g, checkout, ran = nestedScene(t)
	p := upstreamPair{g: g}
	sub := filepath.Join(checkout, "sub")
	head := strings.TrimSpace(string(gitOut(t, sub, "rev-parse", "HEAD")))
	p.git(t, checkout, "update-index", "--add", "--cacheinfo", "160000,"+head+",sub")
	p.git(t, checkout, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "--quiet", "--message", "sub")
	return g, checkout, ran
}

// nestedScene is submoduleScene before the outer index holds sub: a repository nested in the
// work tree, which add --all would take in as a gitlink.
func nestedScene(t *testing.T) (g *Git, checkout, ran string) {
	t.Helper()
	g, checkout, ran = plantedCheckout(t, false)
	p := upstreamPair{g: g}
	sub := filepath.Join(checkout, "sub")
	p.git(t, filepath.Dir(checkout), "init", "--quiet", "--initial-branch", "main", sub)
	if err := os.WriteFile(filepath.Join(sub, ".gitattributes"), []byte("* filter=subplant\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.git(t, sub, "add", ".gitattributes")
	p.commit(t, sub, "inner")
	filter := filepath.Join(filepath.Dir(checkout), "subclean")
	if err := os.WriteFile(filter, []byte("#!/bin/sh\necho subclean >>"+ran+"\ncat\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	p.git(t, sub, "config", "filter.subplant.clean", filter)
	later := time.Date(2099, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(sub, "inner"), later, later); err != nil {
		t.Fatal(err)
	}
	return g, checkout, ran
}

// gitOut is git's output in dir, run as upstreamPair.git runs it.
func gitOut(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	c := command(nowhere, untrusted, args...)
	c.Dir = dir
	res, err := (execx.OS{}).Run(context.Background(), c)
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return res.Stdout
}

// Red before review 5's B1 fix: the prompt's status, as bash-git-prompt's gitstatus.sh runs it by
// default (no --ignore-submodules), started a child git in sub, which ran the submodule's filter.
func TestRealPromptStatusRunsNoSubmoduleFilter(t *testing.T) {
	g, checkout, ran := submoduleScene(t)
	res, err := g.PromptGit(context.Background(), checkout, "",
		[]string{"--no-optional-locks", "status", "--untracked-files=normal", "--porcelain", "--branch"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.Stdout), "## main") {
		t.Fatalf("status %q", res.Stdout)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("the prompt's status ran %q", got)
	}
}

// The sweep of review 5's B1 class: no verb gitx runs in a checkout starts a submodule's own
// program, the commit (add and commit refresh the index) included.
func TestRealGitRunsNoSubmoduleProgram(t *testing.T) {
	g, checkout, ran := submoduleScene(t)
	ctx := context.Background()
	steps := map[string]func() error{
		"ProjectHere":  func() error { _, err := g.ProjectHere(ctx, checkout); return err },
		"TopLevel":     func() error { _, err := g.TopLevel(ctx, checkout); return err },
		"ListFiles":    func() error { _, err := g.ListFiles(ctx, checkout); return err },
		"TrackedUnder": func() error { _, err := g.TrackedUnder(ctx, checkout, "."); return err },
		"ChangedPaths": func() error { _, err := g.ChangedPaths(ctx, checkout); return err },
		"Dirty":        func() error { _, err := g.Dirty(ctx, checkout); return err },
		"Head":         func() error { _, err := g.Head(ctx, checkout); return err },
		"Branch":       func() error { _, _, err := g.Branch(ctx, checkout); return err },
		"IsShallow":    func() error { _, err := g.IsShallow(ctx, checkout); return err },
		"Tags":         func() error { _, err := g.Tags(ctx, checkout, "*"); return err },
		"FirstParent":  func() error { _, err := g.FirstParentLog(ctx, checkout, "HEAD"); return err },
	}
	for name, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := ranPrograms(t, ran); got != "" {
			t.Fatalf("%s ran %q", name, got)
		}
	}
	if err := os.WriteFile(filepath.Join(checkout, "first"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@example.com"}} {
		if err := g.SetLocalConfig(ctx, checkout, kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	// add refreshes each gitlink by a status in the submodule and takes no flag to stop it, so
	// a checkout whose index holds one is refused before add runs.
	if err := g.CommitAll(ctx, checkout, "second"); !errors.Is(err, ErrRepositoryProgram) || !strings.Contains(err.Error(), "sub") {
		t.Fatalf("CommitAll: %v", err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("CommitAll ran %q", got)
	}
}

// A repository nested in the work tree but not yet in the index is taken in as a gitlink by
// add, which starts nothing in it; the next CommitAll is then refused.
func TestRealCommitAllTakesInANestedRepositoryRunningNothing(t *testing.T) {
	g, checkout, ran := nestedScene(t)
	ctx := context.Background()
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@example.com"}} {
		if err := g.SetLocalConfig(ctx, checkout, kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.CommitAll(ctx, checkout, "second"); err != nil {
		t.Fatal(err)
	}
	if got := ranPrograms(t, ran); got != "" {
		t.Fatalf("CommitAll ran %q", got)
	}
	if err := g.CommitAll(ctx, checkout, "third"); !errors.Is(err, ErrRepositoryProgram) {
		t.Fatalf("second CommitAll: %v", err)
	}
}
