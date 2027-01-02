package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/procreadshell"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmaintest"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

func TestRefusesAClosedStdout(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(procreadshell.ExitCannotRun))
}

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(procreadshell.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--root", t.TempDir()}); code != int(procreadshell.ExitCannotRun) {
		t.Fatalf("no repository: exit %d", code)
	}
}

// On a real work tree with this repository's own fixtures: clean passes, a published script that
// drops a read's status fails, and an ignored one is not judged.
func TestEndToEndOnARealWorkTree(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: append([]string{"git"}, args...), Dir: root})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %v: %v %+v", args, err, res)
		}
	}
	git("init", "-q")
	write := func(rel, text string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"flagged.bash", "clean.bash"} {
		rel := "tests/fixtures/proc-read-shell/" + name
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		write(rel, string(data))
	}
	const bad = "cat \"/proc/$1/stat\"\n"
	write(".gitignore", "ignored.bash\n")
	write("scripts/qa-trees.tsv", "shell\t.git\npython\t.venv\n")
	write("a.bash", "true\n")
	write("a.yml", "a: 1\n")
	write("ignored.bash", bad)
	git("add", ".")
	if code := run([]string{"--root", root}); code != int(procreadshell.ExitOK) {
		t.Fatalf("clean tree: exit %d", code)
	}
	write("bad.bash", bad)
	if code := run([]string{"--root", root}); code != int(procreadshell.ExitFailed) {
		t.Fatalf("a dropped status passed: exit %d", code)
	}
}
