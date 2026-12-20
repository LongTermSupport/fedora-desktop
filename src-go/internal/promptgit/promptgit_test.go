package promptgit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// checkout is a directory with a .git directory, enough for gitx to find the repository.
func checkout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func app(dir string, f *execx.Fake) (App, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return App{Dir: dir, Runner: f, Stdout: &out, Stderr: &errOut}, &out, &errOut
}

// P1: git's output is the command's output, and its status the command's status.
func TestRunPassesGitsOutputThrough(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "rev-parse"}, execx.Result{Stdout: []byte("/top\n")})
	a, out, errOut := app(checkout(t), f)
	if code := a.Run(context.Background(), []string{"rev-parse", "--show-toplevel"}); code != term.ExitOK {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
	if out.String() != "/top\n" || errOut.Len() != 0 {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

// P2: git's own refusal keeps git's status and words.
func TestRunKeepsGitsRefusal(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"git", "describe"}, execx.Result{ExitCode: 128, Stderr: []byte("fatal: no tag exactly matches\n")})
	a, out, errOut := app(checkout(t), f)
	if code := a.Run(context.Background(), []string{"describe", "--tags", "--exact-match"}); code != 128 {
		t.Fatalf("exit %d", code)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), "no tag exactly matches") {
		t.Fatalf("stdout %q stderr %q", out.String(), errOut.String())
	}
}

// P3: a .git that points elsewhere is ExitConfig, and git never starts.
func TestRunRefusesARedirectingDotGit(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(checkout(t), filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	f := &execx.Fake{}
	a, out, errOut := app(dir, f)
	if code := a.Run(context.Background(), []string{"rev-parse", "--show-toplevel"}); code != term.ExitConfig {
		t.Fatalf("exit %d", code)
	}
	if out.Len() != 0 || !strings.HasPrefix(errOut.String(), "git-prompt-git: ") || len(f.Calls()) != 0 {
		t.Fatalf("stdout %q stderr %q calls %v", out.String(), errOut.String(), f.Calls())
	}
}

// P4: a git the prompt never runs is a usage error, and git never starts.
func TestRunRefusesOtherVerbs(t *testing.T) {
	f := &execx.Fake{}
	a, _, errOut := app(checkout(t), f)
	if code := a.Run(context.Background(), []string{"commit"}); code != term.ExitUsage {
		t.Fatalf("exit %d", code)
	}
	if errOut.Len() == 0 || len(f.Calls()) != 0 {
		t.Fatalf("stderr %q calls %v", errOut.String(), f.Calls())
	}
}

// P5: git that cannot start at all is ExitFailure.
func TestRunFailsWhenGitCannotStart(t *testing.T) {
	f := &execx.Fake{}
	a, _, errOut := app(checkout(t), f)
	if code := a.Run(context.Background(), []string{"remote"}); code != term.ExitFailure || errOut.Len() == 0 {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
}

// P5: git killed by a signal did not give a status of its own: it is ExitFailure with the kill
// named, never a status passed through (issue #713's class).
func TestRunFailsWhenGitIsKilled(t *testing.T) {
	f := &execx.Fake{}
	f.OnError([]string{"git", "remote"}, &execx.ExitError{Name: "git", Code: -1, Signal: syscall.SIGKILL})
	a, _, errOut := app(checkout(t), f)
	if code := a.Run(context.Background(), []string{"remote"}); code != term.ExitFailure || !strings.Contains(errOut.String(), "killed") {
		t.Fatalf("exit %d stderr %q", code, errOut.String())
	}
}

// P6: the directory this command is installed in leaves PATH, so the git it starts is the
// real one and not itself again.
func TestPathWithoutDropsTheDirectoryHoldingSelf(t *testing.T) {
	shim, realDir := t.TempDir(), t.TempDir()
	self := filepath.Join(shim, "git")
	for _, p := range []string{self, filepath.Join(realDir, "git")} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := t.TempDir()
	if err := os.Symlink(shim, filepath.Join(link, "s")); err != nil {
		t.Fatal(err)
	}
	path := strings.Join([]string{shim, filepath.Join(link, "s"), "", realDir, "/nonexistent"}, string(os.PathListSeparator))
	want := strings.Join([]string{"", realDir, "/nonexistent"}, string(os.PathListSeparator))
	if got, err := PathWithout(path, self); err != nil || got != want {
		t.Fatalf("got %q, %v want %q", got, err, want)
	}
	if _, err := PathWithout(path, filepath.Join(shim, "gone")); err == nil {
		t.Fatal("a self that is not there was no error")
	}
}

// P7: --prompt-walk prints the walked git directory's identity, refuses as P3 does, and runs no git.
func TestRunWalkPrintsTheWalkedDirectory(t *testing.T) {
	f := &execx.Fake{}
	a, out, errOut := app(checkout(t), f)
	if code := a.Run(context.Background(), []string{WalkFlag}); code != term.ExitOK || strings.Count(out.String(), ":") < 2 || errOut.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
	dir := t.TempDir()
	if err := os.Symlink(checkout(t), filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	a, out, _ = app(dir, f)
	if code := a.Run(context.Background(), []string{WalkFlag}); code != term.ExitConfig || out.Len() != 0 {
		t.Fatalf("exit %d stdout %q", code, out.String())
	}
	if len(f.Calls()) != 0 {
		t.Fatalf("ran %v", f.Calls())
	}
}
