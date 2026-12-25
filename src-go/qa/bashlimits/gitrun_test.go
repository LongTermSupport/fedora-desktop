package bashlimits

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// fakeGit answers by the first two arguments of the call; a reply starting "!" is a refusal.
type fakeGit map[string]string

func (f fakeGit) Run(_ context.Context, _ string, args ...string) (string, error) {
	reply, ok := f[strings.Join(args[:min(2, len(args))], " ")]
	switch {
	case !ok:
		return "", errors.New("unexpected call: " + strings.Join(args, " "))
	case strings.HasPrefix(reply, "!"):
		return "", &RefusedError{Args: args, Stderr: reply[1:]}
	}
	return reply, nil
}

func TestListFilesDropsDuplicates(t *testing.T) {
	r := gitRepo{fakeGit{"ls-files -z": "a\x00b\x00a\x00"}, "."}
	got, err := r.listFiles(context.Background())
	if err != nil || len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := (gitRepo{fakeGit{}, "."}).listFiles(context.Background()); err == nil {
		t.Fatal("a failed ls-files was not an error")
	}
}

func TestFileAtRef(t *testing.T) {
	ctx := context.Background()
	have := fakeGit{"rev-parse --verify": "abc\n", "ls-tree --name-only": "x.txt\n", "show HEAD:x.txt": "body\n"}
	if text, found, err := (gitRepo{have, "."}).fileAtRef(ctx, "HEAD", "x.txt"); err != nil || !found || text != "body\n" {
		t.Fatalf("got %q, %v, %v", text, found, err)
	}
	absent := fakeGit{"rev-parse --verify": "abc\n", "ls-tree --name-only": "\n"}
	if _, found, err := (gitRepo{absent, "."}).fileAtRef(ctx, "HEAD", "x.txt"); err != nil || found {
		t.Fatalf("found=%v, %v", found, err)
	}
	if _, _, err := (gitRepo{fakeGit{"rev-parse --verify": "!"}, "."}).fileAtRef(ctx, "HAED", "x.txt"); err == nil {
		t.Fatal("an unresolvable ref was not an error")
	}
	if _, _, err := (gitRepo{fakeGit{"rev-parse --verify": "abc\n"}, "."}).fileAtRef(ctx, "HEAD", "x.txt"); err == nil {
		t.Fatal("a failed ls-tree was not an error")
	}
	noShow := fakeGit{"rev-parse --verify": "abc\n", "ls-tree --name-only": "x.txt\n"}
	if _, _, err := (gitRepo{noShow, "."}).fileAtRef(ctx, "HEAD", "x.txt"); err == nil {
		t.Fatal("a failed show was not an error")
	}
}

func TestMergeBaseWithDefault(t *testing.T) {
	ctx := context.Background()
	ok := fakeGit{"symbolic-ref --quiet": "refs/remotes/origin/F44\n", "merge-base HEAD": "abc123\n"}
	if got, err := (gitRepo{ok, "."}).mergeBaseWithDefault(ctx); err != nil || got != "abc123" {
		t.Fatalf("got %q, %v", got, err)
	}
	unset := fakeGit{"symbolic-ref --quiet": "!"}
	if _, err := (gitRepo{unset, "."}).mergeBaseWithDefault(ctx); err == nil || !strings.Contains(err.Error(), "default branch") {
		t.Fatalf("an unknown default branch: %v", err)
	}
	if _, err := (gitRepo{fakeGit{}, "."}).mergeBaseWithDefault(ctx); err == nil || strings.Contains(err.Error(), "default branch") {
		t.Fatalf("a git failure that is not a refusal: %v", err)
	}
	noBase := fakeGit{"symbolic-ref --quiet": "refs/remotes/origin/F44\n"}
	if _, err := (gitRepo{noBase, "."}).mergeBaseWithDefault(ctx); err == nil {
		t.Fatal("a failed merge-base was not an error")
	}
}

func TestOSGitSeparatesRefusalFromFailure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	gitIn(t, root, "init", "-q")
	_, err := OSGit{}.Run(ctx, root, "rev-parse", "--verify", "--quiet", "no-such-ref^{commit}")
	var refused *RefusedError
	if !errors.As(err, &refused) || !strings.Contains(refused.Error(), "rev-parse") {
		t.Fatalf("a refusal in a work tree: %v", err)
	}
	// Outside a work tree the directory is refused before git runs the command (issue #752).
	_, err = OSGit{}.Run(ctx, t.TempDir(), "--version")
	if refusal, isRefusal := errors.AsType[*RefusedError](err); err == nil || isRefusal || !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("outside a work tree: %v, %v", err, refusal)
	}
	_, err = OSGit{}.Run(ctx, "/no/such/directory", "status")
	if refusal, isRefusal := errors.AsType[*RefusedError](err); err == nil || isRefusal {
		t.Fatalf("a missing directory is not a refusal: %v, %v", err, refusal)
	}
	out, err := OSGit{}.Run(ctx, root, "--version")
	if err != nil || !strings.HasPrefix(out, "git version") {
		t.Fatalf("got %q, %v", out, err)
	}
}

// cutRunner says its directory is the top level of a work tree; every other run exits 0 with
// output, or with the given code, then is cut short as given.
type cutRunner struct {
	timedOut, leftover bool
	code               int
}

func (c cutRunner) Run(_ context.Context, cmd proc.Cmd) (proc.Result, error) {
	if slices.Contains(cmd.Argv, "--show-toplevel") {
		return proc.Result{Stdout: cmd.Dir + "\n"}, nil
	}
	return proc.Result{Stdout: "a.bash\n", Code: c.code, TimedOut: c.timedOut, Leftover: c.leftover}, nil
}

func TestOSGitFailsARunTheRunnerCutShort(t *testing.T) {
	for name, c := range map[string]struct {
		runner cutRunner
		want   string
	}{
		"timed out": {cutRunner{timedOut: true}, "did not finish"},
		"leftover":  {cutRunner{leftover: true}, "left a process holding its output open"},
		// Not git's refusal: that is git's own answer, and this run gave none.
		"failed with a leftover": {cutRunner{leftover: true, code: 128}, "left a process holding its output open"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := OSGit{Runner: c.runner}.Run(context.Background(), t.TempDir(), "ls-files")
			if refusal, isRefusal := errors.AsType[*RefusedError](err); err == nil || isRefusal || out != "" {
				t.Fatalf("got %q, %v (refusal %v)", out, err, refusal)
			}
			if !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "git ls-files") {
				t.Fatalf("the error does not name the command and its verdict: %v", err)
			}
		})
	}
}
