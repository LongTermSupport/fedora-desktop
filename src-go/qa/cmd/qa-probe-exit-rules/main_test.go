package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/probeexitrules"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the verdict, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(probeexitrules.ExitCannotRun))
}

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(probeexitrules.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(probeexitrules.ExitCannotRun) {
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

// realRun runs the gate with the real git and semgrep over a work tree holding the project's
// own rule and fixtures plus files.
func realRun(t *testing.T, files map[string]string) (probeexitrules.ExitCode, string) {
	t.Helper()
	root := t.TempDir()
	all := map[string]string{
		"scripts/qa-trees.tsv":                         "shell\t.semgrep\npython\t.venv\n",
		".semgrep/probe-exit.yml":                      projectFile(t, ".semgrep/probe-exit.yml"),
		".semgrep/probe-exit.py":                       projectFile(t, ".semgrep/probe-exit.py"),
		"tests/fixtures/probe-exit-shell/flagged.bash": projectFile(t, "tests/fixtures/probe-exit-shell/flagged.bash"),
		"tests/fixtures/probe-exit-shell/clean.bash":   projectFile(t, "tests/fixtures/probe-exit-shell/clean.bash"),
		"scripts/clean.bash":                           "#!/usr/bin/env bash\necho hi\n",
		"helpers/clean.py":                             "print('hi')\n",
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
	env := probeexitrules.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}}
	code := probeexitrules.Main([]string{"--root", root}, env)
	if code == probeexitrules.ExitCannotRun {
		t.Fatalf("the run could not complete:\n%s", stderr.String())
	}
	return code, stdout.String()
}

const answersFalseOnAnyExit = `import subprocess


def locked(name):
    done = subprocess.run(["dnf", "versionlock", "list"], check=False)
    return done.returncode == 0
`

// The real semgrep, with the project's own rule and fixtures, passes a clean tree and reports
// both halves.
func TestTheRealToolsJudgeBothHalves(t *testing.T) {
	if code, out := realRun(t, nil); code != probeexitrules.ExitOK || !strings.Contains(out, "passed: 2 failed: 0\n") {
		t.Fatalf("clean tree: exit %d\n%s", code, out)
	}
	code, out := realRun(t, map[string]string{
		"helpers/bad.py":   answersFalseOnAnyExit,
		"scripts/bad.bash": "#!/usr/bin/env bash\nif ! pgrep -x foo >/dev/null; then\n\techo \"not running\"\nfi\n",
	})
	if code != probeexitrules.ExitFailed {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{
		"helpers/bad.py:6: probe-exit-read-as-answer-python\n",
		"scripts/bad.bash:2: probe-exit-read-as-answer-shell (probe pgrep)\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, out)
		}
	}
}
