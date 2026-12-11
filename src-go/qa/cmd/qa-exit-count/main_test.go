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
	if code := sttrules.ExitCount.Main([]string{"--help"}, env); code != sttrules.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if !strings.HasPrefix(stdout.String(), "usage: qa-exit-count ") {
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
// rule file and fixture plus files, so the rule file semgrep reads is the one the gate ships.
func realRun(t *testing.T, files map[string]string) outcome {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"scripts/qa-trees.tsv":    "shell\t.semgrep\npython\t.venv\n",
		".semgrep/exit-count.yml": projectFile(t, ".semgrep/exit-count.yml"),
		".semgrep/exit-count.py":  projectFile(t, ".semgrep/exit-count.py"),
		"tools/good.py":           countAsCount,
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
	code := sttrules.ExitCount.Main([]string{"--root", root}, env)
	if strings.Contains(stdout.String()+stderr.String(), root) {
		t.Fatalf("the checkout path is in the output:\n%s%s", stdout.String(), stderr.String())
	}
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// The Plan 00286 Task 3.2 shape (rpm handed a list, its status accepted only as 0 or 1) and the
// same call whose status is checked against the count of misses its output shows.
const (
	countAsCode = "import subprocess\n\n\ndef owned(paths):\n" +
		"    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
		"    if done.returncode not in (0, 1):\n        raise RuntimeError(done.stderr)\n"
	countAsCount = "import subprocess\n\n\ndef owned(paths, misses):\n" +
		"    done = subprocess.run([\"rpm\", \"-qf\", *paths], check=False)\n" +
		"    if done.stderr or done.returncode != min(misses, 254):\n        raise RuntimeError(done.stderr)\n"
)

// The real semgrep, with the project's rule file, passes the count read as a count.
func TestRealSemgrepPassesTheCountReadAsACount(t *testing.T) {
	got := realRun(t, nil)
	if got.code != sttrules.ExitOK || !strings.HasSuffix(got.stdout, "passed: 1 failed: 0\n") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}

// The count read as a code is reported under the gate's own heading, and the clean file is not.
func TestRealSemgrepReportsTheCountReadAsACode(t *testing.T) {
	got := realRun(t, map[string]string{"tools/bad.py": countAsCode})
	if got.code != sttrules.ExitFailed || strings.Contains(got.stdout, "tools/good.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, want := range []string{"tools/bad.py:6: exit-count-read-as-code\n", "passed: 1 failed: 1\n"} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// The rule edited into one its fixture disproves (rpm's name no longer matched) fails its fixture,
// rather than reporting a clean tree.
func TestRealSemgrepFailsARuleItsFixtureDisproves(t *testing.T) {
	rules := strings.ReplaceAll(projectFile(t, ".semgrep/exit-count.yml"), "rpm(?:keys|query|verify)?", "dnf")
	got := realRun(t, map[string]string{".semgrep/exit-count.yml": rules})
	if got.code != sttrules.ExitFailed || !strings.Contains(got.stderr, ".semgrep/exit-count.yml failed its fixture .semgrep/exit-count.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}
