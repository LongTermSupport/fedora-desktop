package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/hookspath"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(hookspath.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(hookspath.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

// checkout is a real git work tree with an executable pre-commit hook in scripts/git-hooks and
// no core.hooksPath: R84's checkout.
func checkout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	hooks := filepath.Join(root, "scripts", "git-hooks")
	if err := os.MkdirAll(hooks, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	git(t, root, "init", "-q")
	return root
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	res, err := proc.OS{}.Run(t.Context(), proc.Cmd{Argv: append([]string{"git"}, args...), Dir: root, Env: isolated()})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v %s", args, err, res.Stderr)
	}
}

// isolated keeps the machine's own git configuration out of the tests.
func isolated() []string {
	return []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
}

func runIn(t *testing.T, root string) (hookspath.ExitCode, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := newEnv(&out, &errOut, root)
	env.HooksPath = func(r string) (string, bool, error) { return hooksPathWith(r, isolated()) }
	return hookspath.Main(nil, env), out.String(), errOut.String()
}

// R84 red, then green: the same checkout fails with no core.hooksPath and passes once the
// value the play sets is there.
func TestARealCheckoutWithoutHooksPathFailsAndWithItPasses(t *testing.T) {
	root := checkout(t)
	code, _, errText := runIn(t, root)
	if code != hookspath.ExitFailed || !strings.Contains(errText, "core.hooksPath is not set") {
		t.Fatalf("unhooked checkout: exit %d, stderr %s", code, errText)
	}
	git(t, root, "config", "--local", "core.hooksPath", "scripts/git-hooks")
	code, out, errText := runIn(t, root)
	if code != hookspath.ExitOK || !strings.Contains(out, "HOOKS-PATH-OK") {
		t.Fatalf("hooked checkout: exit %d, stdout %s, stderr %s", code, out, errText)
	}
}

// A linked worktree shares the repository's config, and the relative value is taken from the
// worktree's own root, as git takes it.
func TestALinkedWorktreeIsJudgedFromItsOwnRoot(t *testing.T) {
	root := checkout(t)
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", "x")
	git(t, root, "config", "--local", "core.hooksPath", "scripts/git-hooks")
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, root, "worktree", "add", "-q", wt)
	if code, _, errText := runIn(t, wt); code != hookspath.ExitOK {
		t.Fatalf("worktree: exit %d, stderr %s", code, errText)
	}
}

// Issue #752: a directory inside another checkout is refused, not answered by that checkout's
// configuration.
func TestARootInsideAnotherCheckoutIsRefused(t *testing.T) {
	inner := filepath.Join(checkout(t), "copy")
	if err := os.Mkdir(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	var notTop *gittree.NotTopLevelError
	if _, _, err := hooksPathWith(inner, isolated()); !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want the root refused as not its work tree's top level", err)
	}
}

func TestAGitThatFailsIsAnError(t *testing.T) {
	root := checkout(t)
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core\nbroken"), 0o600); err != nil {
		t.Fatal(err)
	}
	// git refuses the broken config at the first question it is asked, the top-level check.
	if _, _, err := hooksPathWith(root, isolated()); err == nil || !strings.Contains(err.Error(), "bad config") {
		t.Fatalf("a broken config read as %v", err)
	}
}
