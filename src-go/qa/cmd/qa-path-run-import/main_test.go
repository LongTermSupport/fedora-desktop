package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/sttrules"
)

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	var stdout bytes.Buffer
	env := sttrules.Env{Stdout: &stdout, Stderr: &bytes.Buffer{}, Cwd: t.TempDir(), Runner: proc.OS{}}
	if code := sttrules.PathRunImport.Main([]string{"--help"}, env); code != sttrules.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if !strings.HasPrefix(stdout.String(), "usage: qa-path-run-import ") {
		t.Fatalf("usage:\n%s", stdout.String())
	}
	if code := run([]string{"--help"}); code != int(sttrules.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(sttrules.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

// projectFile reads a file of the real repository by its path from this package.
func projectFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// outcome is what one run over a real work tree produced.
type outcome struct {
	code           sttrules.ExitCode
	stdout, stderr string
}

// realRun runs the gate with the real git and semgrep over a work tree holding the project's own
// rule file and fixture plus files, so the rule file semgrep reads is the one the gate ships. The
// rule's two all-ok fixtures, a library module with no __main__ block and the fixed form, are
// copied in as ordinary Python files: the engine proves a rule against one fixture per language,
// and the default scope leaves .semgrep/ out, so every run here holds them silent instead.
func realRun(t *testing.T, files map[string]string) outcome {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"scripts/qa-trees.tsv":         "shell\t.semgrep\npython\t.venv\n",
		".semgrep/path-run-import.yml": projectFile(t, ".semgrep/path-run-import.yml"),
		".semgrep/path-run-import.py":  projectFile(t, ".semgrep/path-run-import.py"),
		"tools/nomain.py":              projectFile(t, ".semgrep/path-run-import-nomain.py"),
		"tools/bootstrapped.py":        projectFile(t, ".semgrep/path-run-import-bootstrapped.py"),
	}
	maps.Copy(all, files)
	for rel, text := range all {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"git", "init", "-q"}, {"git", "add", "-A"}} {
		if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: argv, Dir: root}); err != nil || res.Code != 0 {
			t.Fatalf("%v: %v %+v", argv, err, res)
		}
	}
	var stdout, stderr bytes.Buffer
	env := sttrules.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}}
	code := sttrules.PathRunImport.Main([]string{"--root", root}, env)
	if strings.Contains(stdout.String()+stderr.String(), root) {
		t.Fatalf("the checkout path is in the output:\n%s%s", stdout.String(), stderr.String())
	}
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// The issue #708 shape: a runnable file that imports this repository's own package with nothing
// put on sys.path first.
const unbootstrapped = "from helpers.play_ledger import plays\n\n\ndef main():\n    return plays\n\n\n" +
	"if __name__ == \"__main__\":\n    main()\n"

// The real semgrep, with the project's rule file, passes a library module with no __main__ block
// and a runnable file that puts the checkout root on sys.path before its own-package import.
func TestRealSemgrepPassesALibraryAndABootstrappedCommand(t *testing.T) {
	got := realRun(t, nil)
	if got.code != sttrules.ExitOK || !strings.HasSuffix(got.stdout, "passed: 2 failed: 0\n") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}

// An unbootstrapped own-package import is reported under the gate's own heading, and the clean
// files are not.
func TestRealSemgrepReportsAnUnbootstrappedImport(t *testing.T) {
	got := realRun(t, map[string]string{"tools/bad.py": unbootstrapped})
	if got.code != sttrules.ExitFailed || strings.Contains(got.stdout, "tools/nomain.py") || strings.Contains(got.stdout, "tools/bootstrapped.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, want := range []string{"tools/bad.py:1: path-run-import-unbootstrapped\n", "passed: 2 failed: 1\n"} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// The rule edited into one its fixture disproves (the helpers package misnamed) fails its
// fixture, rather than reporting a clean tree.
func TestRealSemgrepFailsARuleItsFixtureDisproves(t *testing.T) {
	rules := strings.ReplaceAll(projectFile(t, ".semgrep/path-run-import.yml"), "^(helpers|tests)", "^(helperz|tests)")
	got := realRun(t, map[string]string{".semgrep/path-run-import.yml": rules})
	if got.code != sttrules.ExitFailed || !strings.Contains(got.stderr, ".semgrep/path-run-import.yml failed its fixture .semgrep/path-run-import.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}
