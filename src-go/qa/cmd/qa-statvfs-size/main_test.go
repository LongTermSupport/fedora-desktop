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
	if code := sttrules.StatvfsSize.Main([]string{"--help"}, env); code != sttrules.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if !strings.HasPrefix(stdout.String(), "usage: qa-statvfs-size ") {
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
		"scripts/qa-trees.tsv":      "shell\t.semgrep\npython\t.venv\n",
		".semgrep/statvfs-size.yml": projectFile(t, ".semgrep/statvfs-size.yml"),
		".semgrep/statvfs-size.py":  projectFile(t, ".semgrep/statvfs-size.py"),
		"tools/good.py":             sizedByFragment,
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
	code := sttrules.StatvfsSize.Main([]string{"--root", root}, env)
	if strings.Contains(stdout.String()+stderr.String(), root) {
		t.Fatalf("the checkout path is in the output:\n%s%s", stdout.String(), stderr.String())
	}
	return outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// The issue #657 shape (free space sized by the I/O size) and the same reading sized by the
// fragment size.
const (
	sizedByIOSize = "import os\n\n\ndef free_kib(path):\n" +
		"    st = os.statvfs(path)\n" +
		"    return st.f_bavail * st.f_bsize // 1024\n"
	sizedByFragment = "import os\n\n\ndef free_kib(path):\n" +
		"    st = os.statvfs(path)\n" +
		"    return st.f_bavail * st.f_frsize // 1024\n"
)

// The real semgrep, with the project's rule file, passes a count sized by the fragment size.
func TestRealSemgrepPassesACountSizedByTheFragmentSize(t *testing.T) {
	got := realRun(t, nil)
	if got.code != sttrules.ExitOK || !strings.HasSuffix(got.stdout, "passed: 1 failed: 0\n") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}

// A count sized by the I/O size is reported under the gate's own heading, and the clean file is not.
func TestRealSemgrepReportsACountSizedByTheIOSize(t *testing.T) {
	got := realRun(t, map[string]string{"tools/bad.py": sizedByIOSize})
	if got.code != sttrules.ExitFailed || strings.Contains(got.stdout, "tools/good.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, want := range []string{"tools/bad.py:6: statvfs-block-size\n", "passed: 1 failed: 1\n"} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
}

// The rule edited into one its fixture disproves (f_namemax read as the count) fails its fixture,
// rather than reporting a clean tree.
func TestRealSemgrepFailsARuleItsFixtureDisproves(t *testing.T) {
	rules := strings.ReplaceAll(projectFile(t, ".semgrep/statvfs-size.yml"), "$S.f_bavail", "$S.f_namemax")
	rules = strings.ReplaceAll(rules, "bavail|", "namemax|")
	got := realRun(t, map[string]string{".semgrep/statvfs-size.yml": rules})
	if got.code != sttrules.ExitFailed || !strings.Contains(got.stderr, ".semgrep/statvfs-size.yml failed its fixture .semgrep/statvfs-size.py") {
		t.Fatalf("exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
}
