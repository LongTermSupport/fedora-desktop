package gittree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// fakeGit answers the one question Open asks with a fixed result, and records what it was asked.
type fakeGit struct {
	res   proc.Result
	err   error
	asked []proc.Cmd
}

func (f *fakeGit) Run(_ context.Context, c proc.Cmd) (proc.Result, error) {
	f.asked = append(f.asked, c)
	return f.res, f.err
}

// same is the symlink resolution of a tree with no links.
func same(p string) (string, error) { return p, nil }

func TestOpenAcceptsTheTopLevelAndBuildsCommandsInIt(t *testing.T) {
	git := &fakeGit{res: proc.Result{Stdout: "/r\n"}}
	tree, err := Open(context.Background(), git, same, "/r")
	if err != nil {
		t.Fatal(err)
	}
	want := proc.Cmd{Argv: []string{"git", "rev-parse", "--show-toplevel"}, Dir: "/r"}
	if len(git.asked) != 1 || !slices.Equal(git.asked[0].Argv, want.Argv) || git.asked[0].Dir != want.Dir {
		t.Fatalf("asked %+v, want one %+v", git.asked, want)
	}
	c := tree.Cmd("ls-files", "-z")
	if !slices.Equal(c.Argv, []string{"git", "ls-files", "-z"}) || c.Dir != "/r" {
		t.Fatalf("Cmd = %+v", c)
	}
	if tree.Top() != "/r" {
		t.Fatalf("Top = %q", tree.Top())
	}
}

// The originating shape (issue #752): a copy of a commit placed inside another checkout, where git
// answers for the enclosing checkout.
func TestOpenRefusesARootInsideAnotherCheckout(t *testing.T) {
	git := &fakeGit{res: proc.Result{Stdout: "/outer\n"}}
	_, err := Open(context.Background(), git, same, "/outer/copy")
	var notTop *NotTopLevelError
	if !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want a NotTopLevelError", err)
	}
	if notTop.Root != "/outer/copy" || notTop.TopLevel != "/outer" {
		t.Fatalf("got %+v", notTop)
	}
	for _, part := range []string{"/outer/copy", "/outer)", "not the top level"} {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("message %q lacks %q", err, part)
		}
	}
}

func TestOpenRefusesARootBelowItsWorkTreesTop(t *testing.T) {
	git := &fakeGit{res: proc.Result{Stdout: "/r\n"}}
	_, err := Open(context.Background(), git, same, "/r/src-go")
	var notTop *NotTopLevelError
	if !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want a NotTopLevelError", err)
	}
}

func TestOpenComparesBothSidesFreeOfSymlinks(t *testing.T) {
	eval := func(p string) (string, error) { return strings.Replace(p, "/link", "/real", 1), nil }
	git := &fakeGit{res: proc.Result{Stdout: "/real\n"}}
	tree, err := Open(context.Background(), git, eval, "/link")
	if err != nil {
		t.Fatal(err)
	}
	if tree.Top() != "/link" {
		t.Fatalf("Top = %q, want the root as given", tree.Top())
	}
}

func TestOpenRefusesAnUnresolvableTopLevel(t *testing.T) {
	eval := func(p string) (string, error) {
		if p == "/gone" {
			return "", errors.New("no such file")
		}
		return p, nil
	}
	git := &fakeGit{res: proc.Result{Stdout: "/gone\n"}}
	if _, err := Open(context.Background(), git, eval, "/r"); err == nil || !strings.Contains(err.Error(), "/gone") {
		t.Fatalf("err = %v, want one naming the top level", err)
	}
}

func TestOpenNamesARootGitFindsNoWorkTreeAt(t *testing.T) {
	git := &fakeGit{res: proc.Result{Code: 128, Stderr: "fatal: not a git repository\n"}}
	_, err := Open(context.Background(), git, same, "/r")
	if err == nil || !strings.Contains(err.Error(), "/r") || !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenRefusesAnAnswerTheRunnerCutShort(t *testing.T) {
	for name, res := range map[string]proc.Result{
		"timed out": {Stdout: "/r\n", TimedOut: true, Code: -1},
		"leftover":  {Stdout: "/r\n", Leftover: true},
		"empty":     {},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Open(context.Background(), &fakeGit{res: res}, same, "/r"); err == nil {
				t.Fatal("an answer the runner cut short, or none, was taken as the top level")
			}
		})
	}
}

// A failed git that left a process is reported as cut short, not as "no work tree here".
func TestOpenNamesAFailedGitThatLeftAProcessAsCutShort(t *testing.T) {
	git := &fakeGit{res: proc.Result{Code: 128, Stderr: "fatal: not a git repository\n", Leftover: true}}
	_, err := Open(context.Background(), git, same, "/r")
	if err == nil || !strings.Contains(err.Error(), "left a process") || strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenPassesOnAGitThatCouldNotStart(t *testing.T) {
	cause := errors.New("git: not installed")
	_, err := Open(context.Background(), &fakeGit{err: cause}, same, "/r")
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want it to wrap %v", err, cause)
	}
}

// The real git: a directory inside a work tree is refused, its top level accepted.
func TestOpenWithTheRealGit(t *testing.T) {
	outer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q", outer}})
	if err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	copyDir := filepath.Join(outer, "copy")
	if err := os.Mkdir(copyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), proc.OS{}, filepath.EvalSymlinks, outer); err != nil {
		t.Fatalf("the top level was refused: %v", err)
	}
	var notTop *NotTopLevelError
	if _, err := Open(context.Background(), proc.OS{}, filepath.EvalSymlinks, copyDir); !errors.As(err, &notTop) {
		t.Fatalf("a directory inside the work tree: err = %v, want a NotTopLevelError", err)
	}
}

// A Tree that Open did not make holds no directory, and git run with none answers for the
// gate's own (issue #752). Its Cmd must stop the gate, never build that command.
func TestAZeroTreeBuildsNoCommand(t *testing.T) {
	defer func() {
		got, isText := recover().(string)
		if !isText || !strings.Contains(got, "a Tree that Open did not make") {
			t.Errorf("a zero Tree's Cmd did not stop the gate: %q", got)
		}
	}()
	cmd := Tree{}.Cmd("status")
	t.Errorf("a zero Tree built %v in directory %q", cmd.Argv, cmd.Dir)
}

// git takes GIT_DIR before it looks for a work tree, and then calls the current directory the top. It
// sets the variable itself for a hook in a linked worktree.
func TestOpenWithARepositoryNamedInTheEnvironment(t *testing.T) {
	outer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copied, own := filepath.Join(outer, "copy"), filepath.Join(outer, "own")
	for _, dir := range []string{outer, copied, own} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{outer, own} {
		res, err := (proc.OS{}).Run(t.Context(), proc.Cmd{Argv: []string{"git", "init", "-q", "."}, Dir: dir})
		if err != nil || res.Code != 0 {
			t.Fatalf("git init in %s: %v %+v", dir, err, res)
		}
	}
	for _, c := range []struct {
		name, root, gitDir string
		ok                 bool
	}{
		{"a copy, the outer repository named", copied, filepath.Join(outer, ".git"), false},
		{"a top level, another repository named", own, filepath.Join(outer, ".git"), false},
		{"a top level, its own repository named", own, filepath.Join(own, ".git"), true},
		{"a top level, its own named from there", own, ".git", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("GIT_DIR", c.gitDir)
			_, err := Open(t.Context(), proc.OS{}, filepath.EvalSymlinks, c.root)
			if (err == nil) != c.ok {
				t.Fatalf("Open = %v, want accepted: %v", err, c.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "GIT_DIR") {
				t.Fatalf("message %q does not name GIT_DIR", err)
			}
		})
	}
}
