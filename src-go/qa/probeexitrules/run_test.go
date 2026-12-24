package probeexitrules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport/selftestfake"
)

const (
	flaggedFixture = "#!/usr/bin/env bash\nif ! sudo test -d /x; then # finding\n\techo absent\nfi\n"
	cleanFixture   = "#!/usr/bin/env bash\nif ! command -v x >/dev/null; then\n\techo absent\nfi\n"
	probeScript    = "#!/usr/bin/env bash\nif ! pgrep -x foo >/dev/null; then\n\techo \"not running\"\nfi\n"
)

// fakeRunner answers semgrep from its fields and runs the real git, which only lists files.
type fakeRunner struct {
	versionEr error
	test      func(argv []string) (proc.Result, error)
	scan      func(argv []string) proc.Result
	scans     [][]string
}

func (f *fakeRunner) Run(ctx context.Context, cmd proc.Cmd) (proc.Result, error) {
	if cmd.Argv[0] == "git" {
		return proc.OS{}.Run(ctx, cmd)
	}
	switch {
	case slices.Contains(cmd.Argv, "--version"):
		return proc.Result{Stdout: "1.0\n"}, f.versionEr
	case selftestfake.IsSelfTest(cmd.Argv):
		if f.test != nil {
			return f.test(cmd.Argv)
		}
		return selftestfake.Passing(cmd.Argv)
	}
	f.scans = append(f.scans, cmd.Argv)
	return f.scan(cmd.Argv), nil
}

// handed is the files after the last option of a semgrep scan argv.
func handed(argv []string) []string { return argv[slices.Index(argv, "--quiet")+1:] }

func reportFor(t *testing.T, scanned []string, results []semgrepreport.Result) proc.Result {
	t.Helper()
	data, err := json.Marshal(map[string]any{"results": results, "errors": []any{}, "paths": map[string]any{"scanned": scanned}})
	if err != nil {
		t.Fatal(err)
	}
	return proc.Result{Stdout: string(data)}
}

type world struct {
	t      *testing.T
	root   string
	fake   *fakeRunner
	stdout bytes.Buffer
	stderr bytes.Buffer
}

func newWorld(t *testing.T, files map[string]string) *world {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, root: root, fake: &fakeRunner{}}
	w.fake.scan = func(argv []string) proc.Result { return reportFor(t, handed(argv), nil) }
	all := map[string]string{
		rulesPath:              "rules:\n  - id: probe-exit-read-as-answer-python\n",
		pyFixturePath:          "# ruleid: probe-exit-read-as-answer-python\nreturn r.returncode == 0\n",
		flaggedPath:            flaggedFixture,
		cleanPath:              cleanFixture,
		"scripts/qa-trees.tsv": "shell\t.semgrep\npython\t.venv\n",
		"scripts/tool.bash":    "#!/usr/bin/env bash\necho hi\n",
		"helpers/mod.py":       "print('hi')\n",
	}
	for k, v := range files {
		if v == "" {
			delete(all, k)
		} else {
			all[k] = v
		}
	}
	for rel, text := range all {
		path := filepath.Join(root, filepath.FromSlash(rel))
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
	return w
}

func (w *world) run(args ...string) ExitCode {
	env := Env{Stdout: &w.stdout, Stderr: &w.stderr, Cwd: w.root, Runner: w.fake}
	return Main(append([]string{"--root", w.root}, args...), env)
}

func (w *world) want(code, got ExitCode, parts ...string) {
	w.t.Helper()
	if got != code {
		w.t.Fatalf("exit %d, want %d\nstdout:\n%s\nstderr:\n%s", got, code, w.stdout.String(), w.stderr.String())
	}
	out := w.stdout.String() + w.stderr.String()
	for _, p := range parts {
		if !strings.Contains(out, p) {
			w.t.Fatalf("output lacks %q:\n%s", p, out)
		}
	}
}

func TestHelpAndUsageErrors(t *testing.T) {
	w := newWorld(t, nil)
	w.want(ExitOK, w.run("--help"), "usage: qa-probe-exit-rules")
	w = newWorld(t, nil)
	w.want(ExitCannotRun, w.run("--nope"), "ERROR: unknown argument '--nope'", "usage:")
}

func TestSemgrepMissingIsExitTwo(t *testing.T) {
	w := newWorld(t, nil)
	w.fake.versionEr = exec.ErrNotFound
	w.want(ExitCannotRun, w.run(), "semgrep not found: run ./playbooks/imports/play-python.yml")
}

func TestACleanTreePasses(t *testing.T) {
	w := newWorld(t, map[string]string{
		"playbooks/play-x.yml":       "- hosts: all\n  tasks:\n    - shell: echo hi\n",
		"files/x/run.bash.j2":        "#!/usr/bin/env bash\necho {{ x }}\n",
		"roles/vendor/v/tasks/a.yml": "- shell: if ! pgrep x; then echo none; fi\n",
	})
	w.want(ExitOK, w.run(), "scanned: 1 Python file(s) with semgrep, 1 shell file(s), 1 shell template(s) and 1 YAML file(s) with the shell rule\n", "passed: 4 failed: 0\n")
}

func TestEveryKindOfFileIsJudgedAndFindingsSorted(t *testing.T) {
	w := newWorld(t, map[string]string{
		"scripts/bad.bash":    probeScript,
		"files/bin/bad":       probeScript,
		"files/x/bad.sh.j2":   "#!/usr/bin/env bash\nif ! pgrep -x {{ n }} >/dev/null; then\n\techo gone\nfi\n",
		"tasks/bad.yml":       "- name: x\n  shell: |\n    if ! pgrep -x foo >/dev/null; then\n      echo gone\n    fi\n",
		"helpers/bad.py":      "print('x')\n",
		"files/x/note.txt.j2": "if ! pgrep -x foo; then echo gone; fi\n",
		"docs/example.yml":    "- shell: if ! pgrep -x foo; then echo gone; fi\n",
	})
	w.fake.scan = func(argv []string) proc.Result {
		r := semgrepreport.Result{CheckID: "x.probe-exit-read-as-answer-python", Path: "./helpers/bad.py"}
		r.Start.Line = 1
		return reportFor(t, handed(argv), []semgrepreport.Result{r})
	}
	w.want(ExitFailed, w.run(),
		"files/bin/bad:2: probe-exit-read-as-answer-shell (probe pgrep)\n"+
			"files/x/bad.sh.j2:2: probe-exit-read-as-answer-shell (probe pgrep)\n"+
			"helpers/bad.py:1: probe-exit-read-as-answer-python\n"+
			"scripts/bad.bash:2: probe-exit-read-as-answer-shell (probe pgrep)\n"+
			"tasks/bad.yml:3: probe-exit-read-as-answer-shell (probe pgrep)\n",
		"5 finding(s) in 5 file(s)", "passed: 2 failed: 5\n")
}

// The ccy tree is the ccy repository's code: it is out of the judged files, named or not.
func TestTheCcyTreeIsNotJudged(t *testing.T) {
	w := newWorld(t, map[string]string{"files/var/local/claude-yolo/lib/x.bash": probeScript})
	w.want(ExitOK, w.run(), "passed: 2 failed: 0\n")
	w = newWorld(t, map[string]string{"files/var/local/claude-yolo/lib/x.bash": probeScript})
	w.want(ExitOK, w.run("files/var/local/claude-yolo/lib/x.bash"), "passed: 0 failed: 0\n")
}

// The dead copy of the ccy image's tree reaches no host (the image copies the release's tree), so
// it is out of the judged files too; its agent-bus part is this repository's and stays judged.
func TestTheOptCcyTreeIsNotJudgedButItsAgentBusIs(t *testing.T) {
	w := newWorld(t, map[string]string{"files/opt/claude-yolo/skills/browsing/x.bash": probeScript})
	w.want(ExitOK, w.run(), "passed: 2 failed: 0\n")
	w = newWorld(t, map[string]string{"files/opt/claude-yolo/skills/browsing/x.bash": probeScript})
	w.want(ExitOK, w.run("files/opt/claude-yolo/skills/browsing/x.bash"), "passed: 0 failed: 0\n")
	w = newWorld(t, map[string]string{"files/opt/claude-yolo/optional/agent-bus/x.bash": probeScript})
	w.want(ExitFailed, w.run("files/opt/claude-yolo/optional/agent-bus/x.bash"),
		"files/opt/claude-yolo/optional/agent-bus/x.bash:")
}

func TestTheRulesFixturesAreNotPartOfTheSweep(t *testing.T) {
	w := newWorld(t, nil)
	w.want(ExitOK, w.run(), "1 shell file(s)")
}

func TestNamedPathsAreClassified(t *testing.T) {
	w := newWorld(t, map[string]string{
		"x/bad.yml":   "- shell: |\n    if ! pgrep -x foo >/dev/null; then\n      echo gone\n    fi\n",
		"x/bad.bash":  probeScript,
		"x/script.py": "print('x')\n",
	})
	w.want(ExitFailed, w.run("x/bad.yml", "x/bad.bash"), "x/bad.yml:2:", "x/bad.bash:2:", "passed: 0 failed: 2\n")
	if len(w.fake.scans) != 0 {
		t.Fatalf("semgrep scanned with no Python named: %v", w.fake.scans)
	}
	w = newWorld(t, nil)
	w.want(ExitCannotRun, w.run("../outside.bash"), "outside the repository root")
}

func TestAShellRuleThatFailsItsFixtureIsExitOne(t *testing.T) {
	w := newWorld(t, map[string]string{flaggedPath: "#!/usr/bin/env bash\necho hi # finding\n"})
	w.want(ExitFailed, w.run(), "the shell rule failed its fixture "+flaggedPath)
	w = newWorld(t, map[string]string{cleanPath: probeScript})
	w.want(ExitFailed, w.run(), "the shell rule failed its fixture "+cleanPath)
}

func TestAPythonRuleThatFailsItsFixtureIsExitOne(t *testing.T) {
	w := newWorld(t, nil)
	w.fake.test = selftestfake.Missing
	w.want(ExitFailed, w.run(), rulesPath+" failed its fixture "+pyFixturePath)
}

func TestAFileThatDoesNotParseIsExitTwo(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/broken.bash": "#!/usr/bin/env bash\nif then\n"})
	w.want(ExitCannotRun, w.run(), "scripts/broken.bash")
	w = newWorld(t, map[string]string{"playbooks/broken.yml": "- a: [\n"})
	w.want(ExitCannotRun, w.run(), "playbooks/broken.yml")
}

func TestAFileSemgrepDidNotScanIsExitTwo(t *testing.T) {
	w := newWorld(t, nil)
	w.fake.scan = func([]string) proc.Result { return reportFor(t, nil, nil) }
	w.want(ExitCannotRun, w.run())
}

// In JSON mode semgrep writes why it failed into the report, not on stderr; a run a signal killed
// has the runner's -1, never a status of semgrep's own.
func TestAFailedSemgrepRunSaysWhy(t *testing.T) {
	w := newWorld(t, nil)
	w.fake.scan = func([]string) proc.Result {
		return proc.Result{Code: 2, Stdout: `{"results":[],"errors":[{"type":"Fatal","message":"bad rule in ` + w.root + `/x.yml"}],"paths":{"scanned":[]}}`}
	}
	w.want(ExitCannotRun, w.run(), "semgrep failed (exit 2)", "bad rule in x.yml")
	w = newWorld(t, nil)
	w.fake.scan = func(argv []string) proc.Result {
		res := reportFor(t, handed(argv), nil)
		res.Code = -1
		return res
	}
	w.want(ExitCannotRun, w.run(), "semgrep was killed by a signal")
	w = newWorld(t, nil)
	w.fake.scan = func([]string) proc.Result { return proc.Result{} }
	w.want(ExitCannotRun, w.run(), "semgrep wrote no report on the Python files (exit 0)")
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestAFailedWriteToStdoutIsExitTwo(t *testing.T) {
	w := newWorld(t, nil)
	env := Env{Stdout: failingWriter{}, Stderr: &w.stderr, Cwd: w.root, Runner: w.fake}
	if code := Main([]string{"--root", w.root}, env); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
}
