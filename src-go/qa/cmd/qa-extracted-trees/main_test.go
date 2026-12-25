package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/extractedtrees"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/gittree"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the verdict, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(extractedtrees.ExitCannotRun))
}

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(extractedtrees.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(extractedtrees.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

const header = "# extracted trees\n#   tree\trepository\n"

// repo is a real git repository holding the table (header only) and one file under the tree
// to be frozen, committed; it returns the root and the commit.
func repo(t *testing.T) (root, base string) {
	t.Helper()
	root = t.TempDir()
	write(t, root, extractedtrees.TablePath, header)
	write(t, root, "src-go/internal/clock/clock.go", "package clock\n")
	write(t, root, "docs/notes.md", "# notes\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	return root, strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	res, err := proc.OS{}.Run(t.Context(), proc.Cmd{Argv: append([]string{"git"}, args...), Dir: root, Env: isolated()})
	if err != nil || res.Code != 0 {
		t.Fatalf("git %v: %v %s", args, err, res.Stderr)
	}
	return res.Stdout
}

// isolated keeps the machine's own git configuration out of the tests.
func isolated() []string {
	return []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
}

func runIn(t *testing.T, root string, args ...string) (code extractedtrees.ExitCode, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := newEnv(&out, &errOut, root)
	env.Git = func(ctx context.Context, r string, a ...string) (string, error) {
		return gitWith(ctx, r, isolated(), a...)
	}
	return extractedtrees.Main(args, env), out.String(), errOut.String()
}

// Task 2.1's proof against a real repository. Red: with one row, a modified and a new file
// under the tree fail, naming the repository. Green: the same change passes without the row.
func TestAFrozenTreeRefusesAChangeAndPassesWithoutItsRow(t *testing.T) {
	root, base := repo(t)
	write(t, root, "src-go/internal/clock/clock.go", "package clock\n\n// changed\n")
	write(t, root, "src-go/internal/clock/new.go", "package clock\n")
	write(t, root, "docs/notes.md", "# notes, changed\n")

	write(t, root, extractedtrees.TablePath, header+"src-go/internal/clock\tgithub.com/example/kit\n")
	code, out, errText := runIn(t, root, "--base", base)
	if code != extractedtrees.ExitFailed {
		t.Fatalf("red: exit %d, stdout %s, stderr %s", code, out, errText)
	}
	for _, want := range []string{"src-go/internal/clock/clock.go", "src-go/internal/clock/new.go", "github.com/example/kit"} {
		if !strings.Contains(errText, want) {
			t.Errorf("red: stderr lacks %q: %s", want, errText)
		}
	}

	write(t, root, extractedtrees.TablePath, header)
	if code, out, errText := runIn(t, root, "--base", base); code != extractedtrees.ExitOK {
		t.Fatalf("green: exit %d, stdout %s, stderr %s", code, out, errText)
	}
}

// A checkout reached through a symlink is judged the same, and no message names the real path.
func TestASymlinkedRootIsJudgedTheSame(t *testing.T) {
	root, base := repo(t)
	write(t, root, "src-go/internal/clock/clock.go", "package clock\n\n// changed\n")
	write(t, root, extractedtrees.TablePath, header+"src-go/internal/clock\tgithub.com/example/kit\n")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	code, out, errText := runIn(t, t.TempDir(), "--root", link, "--base", base)
	if code != extractedtrees.ExitFailed || !strings.Contains(errText, "github.com/example/kit") {
		t.Fatalf("exit %d, stdout %s, stderr %s", code, out, errText)
	}
	if strings.Contains(out+errText, root) {
		t.Fatalf("a message names the checkout path: %s%s", out, errText)
	}
}

// A deletion under a frozen tree passes: removing the moved tree is how an extraction ends.
func TestDeletingAFrozenTreePasses(t *testing.T) {
	root, base := repo(t)
	if err := os.RemoveAll(filepath.Join(root, "src-go", "internal", "clock")); err != nil {
		t.Fatal(err)
	}
	write(t, root, extractedtrees.TablePath, header+"src-go/internal/clock\tgithub.com/example/kit\n")
	if code, out, errText := runIn(t, root, "--base", base); code != extractedtrees.ExitOK {
		t.Fatalf("deletion: exit %d, stdout %s, stderr %s", code, out, errText)
	}
}

// Removal-only changes against real git output: a change that only removes lines from a frozen file passes and
// is counted as a removal under a frozen tree; a mode-only change (numstat 0 0) and an added line
// still fail.
func TestARemovalOnlyChangePassesAndAModeOrLineChangeFails(t *testing.T) {
	const frozen = header + "src-go/internal/clock\tgithub.com/example/kit\n"
	root := t.TempDir()
	write(t, root, extractedtrees.TablePath, frozen)
	write(t, root, "src-go/internal/clock/clock.go", "package clock\n\n// keep\n// drop\n")
	write(t, root, "src-go/internal/clock/mode.go", "package clock\n")
	write(t, root, "docs/notes.md", "# notes\n- drop\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "base")
	base := strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))

	write(t, root, "src-go/internal/clock/clock.go", "package clock\n\n// keep\n")
	write(t, root, "docs/notes.md", "# notes\n")
	code, out, errText := runIn(t, root, "--base", base)
	if code != extractedtrees.ExitOK || !strings.Contains(out, "1 only remove lines under a frozen tree") {
		t.Fatalf("removal: exit %d, stdout %s, stderr %s", code, out, errText)
	}

	if err := os.Chmod(filepath.Join(root, "src-go/internal/clock/mode.go"), 0o700); err != nil {
		t.Fatal(err)
	}
	if code, out, errText := runIn(t, root, "--base", base); code != extractedtrees.ExitFailed || !strings.Contains(errText, "mode.go") {
		t.Fatalf("mode change: exit %d, stdout %s, stderr %s", code, out, errText)
	}

	if err := os.Chmod(filepath.Join(root, "src-go/internal/clock/mode.go"), 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, root, "src-go/internal/clock/clock.go", "package clock\n\n// added\n")
	if code, out, errText := runIn(t, root, "--base", base); code != extractedtrees.ExitFailed || !strings.Contains(errText, "clock.go") {
		t.Fatalf("added line: exit %d, stdout %s, stderr %s", code, out, errText)
	}
}

// Issue #752: a directory inside another checkout is refused, not judged by that checkout's diff.
func TestARootInsideAnotherCheckoutIsRefused(t *testing.T) {
	root, base := repo(t)
	inner := filepath.Join(root, "copy")
	if err := os.Mkdir(inner, 0o750); err != nil {
		t.Fatal(err)
	}
	var notTop *gittree.NotTopLevelError
	if _, err := gitWith(t.Context(), inner, isolated(), "merge-base", "HEAD", base); !errors.As(err, &notTop) {
		t.Fatalf("err = %v, want the root refused as not its work tree's top level", err)
	}
}

func TestAGitThatFailsIsAnError(t *testing.T) {
	root, base := repo(t)
	if _, err := gitWith(t.Context(), root, isolated(), "diff", "--no-such-flag", base); err == nil || !strings.Contains(err.Error(), "exited") {
		t.Fatalf("a failing git read as %v", err)
	}
}
