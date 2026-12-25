package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qalock"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the command's output, so qa-lock refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run(context.Background(), []string{"--help"}, osDeps()) }, exitCannotRun)
}

// recordingTaker is a free lock that records the take and whether it was released.
type recordingTaker struct {
	root     string
	noWait   bool
	taken    int
	released int
	err      error
}

func (r *recordingTaker) take(_ context.Context, root string, noWait bool) (func() error, error) {
	r.root, r.noWait = root, noWait
	r.taken++
	if r.err != nil {
		return nil, r.err
	}
	return func() error { r.released++; return nil }, nil
}

func testDeps(r *recordingTaker, out, errOut *strings.Builder) deps {
	return deps{
		taker:  func(string) qalock.Taker { return r.take },
		runner: proc.OS{},
		stdin:  strings.NewReader(""),
		stdout: out,
		stderr: errOut,
	}
}

func TestTheCommandRunsUnderTheLockWithItsOwnExitCode(t *testing.T) {
	r := &recordingTaker{}
	var out, errOut strings.Builder
	code := run(context.Background(), []string{"--name", "qa-go-qa", "--root", "/repo", "--", "sh", "-c", "echo out; echo err >&2; exit 3"}, testDeps(r, &out, &errOut))
	if code != 3 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	if out.String() != "out\n" || errOut.String() != "err\n" {
		t.Fatalf("streams %q %q", out.String(), errOut.String())
	}
	if r.taken != 1 || r.released != 1 || r.root != "/repo" || r.noWait {
		t.Fatalf("taker %+v", r)
	}
}

func TestNoWaitReachesTheLockAndARefusalRunsNothing(t *testing.T) {
	r := &recordingTaker{err: errors.New("the QA lock is held by the QA run 9 (qa-all, ...)")}
	var out, errOut strings.Builder
	marker := filepath.Join(t.TempDir(), "ran")
	code := run(context.Background(), []string{"--no-wait", "--name", "qa-go-qa", "--root", "/repo", "--", "touch", marker}, testDeps(r, &out, &errOut))
	if code != exitCannotRun || !r.noWait {
		t.Fatalf("exit %d, taker %+v", code, r)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the command ran without the lock")
	}
	if !strings.Contains(errOut.String(), "ERROR: qa-go-qa: the QA lock is held by the QA run 9") {
		t.Fatalf("stderr %q", errOut.String())
	}
}

func TestAnInterruptWhileWaitingIsExitInterrupted(t *testing.T) {
	r := &recordingTaker{err: context.Canceled}
	var out, errOut strings.Builder
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := run(ctx, []string{"--name", "n", "--root", "/r", "--", "true"}, testDeps(r, &out, &errOut)); code != exitInterrupted {
		t.Fatalf("exit %d", code)
	}
}

func TestACommandThatCannotStartOrIsKilledIsExitTwo(t *testing.T) {
	r := &recordingTaker{}
	var out, errOut strings.Builder
	if code := run(context.Background(), []string{"--name", "n", "--root", "/r", "--", "/no/such/program"}, testDeps(r, &out, &errOut)); code != exitCannotRun {
		t.Fatalf("missing program: exit %d", code)
	}
	if r.released != 1 {
		t.Fatal("the lock was not released after a command that could not start")
	}
	errOut.Reset()
	if code := run(context.Background(), []string{"--name", "n", "--root", "/r", "--", "sh", "-c", "kill -9 $$"}, testDeps(r, &out, &errOut)); code != exitCannotRun {
		t.Fatalf("killed: exit %d", code)
	}
	if !strings.Contains(errOut.String(), "killed") {
		t.Fatalf("stderr %q", errOut.String())
	}
}

// cutRunner is a runner whose command exits 0 and is then cut short as given.
type cutRunner struct{ res proc.Result }

func (c cutRunner) Run(context.Context, proc.Cmd) (proc.Result, error) { return c.res, nil }

// Issue #718: a command the runner cut short gave no verdict, whatever its exit status.
func TestACommandTheRunnerCutShortIsExitTwo(t *testing.T) {
	for name, c := range map[string]struct {
		res  proc.Result
		want string
	}{
		"timed out": {proc.Result{TimedOut: true}, "true did not finish within its bound"},
		"leftover":  {proc.Result{Leftover: true}, "true left a process holding its output, which was killed"},
		// The runner reports a process left behind by a failed command too: exit 3 is not passed on.
		"failed with a leftover": {proc.Result{Code: 3, Leftover: true}, "true left a process holding its output, which was killed"},
	} {
		t.Run(name, func(t *testing.T) {
			r := &recordingTaker{}
			var out, errOut strings.Builder
			d := testDeps(r, &out, &errOut)
			d.runner = cutRunner{c.res}
			if code := run(context.Background(), []string{"--name", "n", "--root", "/r", "--", "true"}, d); code != exitCannotRun {
				t.Fatalf("exit %d", code)
			}
			if !strings.Contains(errOut.String(), "ERROR: n: "+c.want) || r.released != 1 {
				t.Fatalf("stderr %q, released %d", errOut.String(), r.released)
			}
		})
	}
}

func TestTheCommandLineIsStrict(t *testing.T) {
	cases := map[string][]string{
		"no command":                  {"--name", "n", "--root", "/r", "--"},
		"no separator":                {"--name", "n", "--root", "/r", "true"},
		"no name":                     {"--root", "/r", "--", "true"},
		"no root":                     {"--name", "n", "--", "true"},
		"unknown flag":                {"--nope", "--name", "n", "--root", "/r", "--", "true"},
		"missing value":               {"--name"},
		"flag as value":               {"--name", "--root", "/r", "--", "true"},
		"toolchain-of without a file": {"--name", "n", "--root", "/r", "--toolchain-of", "--", "true"},
		"empty argument":              {},
	}
	for name, args := range cases {
		r := &recordingTaker{}
		var out, errOut strings.Builder
		if code := run(context.Background(), args, testDeps(r, &out, &errOut)); code != exitCannotRun {
			t.Errorf("%s: exit %d", name, code)
		}
		if r.taken != 0 {
			t.Errorf("%s: took the lock", name)
		}
		if !strings.Contains(errOut.String(), "usage: qa-lock") {
			t.Errorf("%s: no usage on stderr: %q", name, errOut.String())
		}
	}
	var out, errOut strings.Builder
	if code := run(context.Background(), []string{"--help"}, testDeps(&recordingTaker{}, &out, &errOut)); code != 0 || !strings.HasPrefix(out.String(), "usage: qa-lock") {
		t.Fatalf("--help: exit %d out %q", code, out.String())
	}
}

// goMod writes a go.mod with the given body and returns its path.
func goMod(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The Go gate runs on the Go CI runs on: the toolchain line, whatever GOTOOLCHAIN the machine
// (the ccy image's is local, on a newer Go) sets.
func TestToolchainOfRunsTheCommandOnTheToolchainLine(t *testing.T) {
	t.Setenv("GOTOOLCHAIN", "local")
	r := &recordingTaker{}
	var out, errOut strings.Builder
	mod := goMod(t, "module m\n\ngo 1.26.0\n\ntoolchain go1.26.11\n")
	code := run(context.Background(), []string{"--name", "qa-go-qa", "--root", "/repo", "--toolchain-of", mod, "--", "sh", "-c", `echo "$GOTOOLCHAIN"`}, testDeps(r, &out, &errOut))
	if code != 0 || out.String() != "go1.26.11\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

func TestToolchainOfRefusesAGoModWithNoToolchainLine(t *testing.T) {
	for name, mod := range map[string]string{
		"no toolchain line": goMod(t, "module m\n\ngo 1.26.0\n"),
		"no file":           filepath.Join(t.TempDir(), "go.mod"),
		"not a go.mod":      goMod(t, "this is not a go.mod\n"),
	} {
		r := &recordingTaker{}
		var out, errOut strings.Builder
		marker := filepath.Join(t.TempDir(), "ran")
		code := run(context.Background(), []string{"--name", "qa-go-qa", "--root", "/repo", "--toolchain-of", mod, "--", "touch", marker}, testDeps(r, &out, &errOut))
		if code != exitCannotRun || r.taken != 0 {
			t.Errorf("%s: exit %d, taker %+v", name, code, r)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("%s: the command ran", name)
		}
		if !strings.Contains(errOut.String(), "ERROR: qa-go-qa: ") {
			t.Errorf("%s: stderr %q", name, errOut.String())
		}
	}
}

// The Go gate's wrapper hands qa-lock src-go's go.mod, so go-qa runs on its toolchain line.
func TestTheGoGateRunsOnSrcGosToolchainLine(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "scripts", "qa-go-qa.bash"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), `--toolchain-of "$ROOT/src-go/go.mod"`) {
		t.Fatal(`scripts/qa-go-qa.bash runs go-qa without --toolchain-of "$ROOT/src-go/go.mod", so a local run judges with whatever Go the machine has`)
	}
}

// nestedRootEnv names the repository a re-run of this test binary takes the lock of, as a QA
// run started inside a QA run.
const nestedRootEnv = "QA_LOCK_TEST_NESTED_ROOT"

// TestANestedRunInheritsTheRealLock is the real chain: this process holds the real lock of a
// scratch repository through run, whose command is a shell running this test binary again, and
// that grandchild takes the same lock with --no-wait. It must inherit the lock (exit 0), not be
// refused by its own grandparent; the shell between them scrubs the environment, so nothing but
// the process tree carries the inheritance.
func TestANestedRunInheritsTheRealLock(t *testing.T) {
	t.Setenv(qalock.TimeoutEnv, "")
	if root := os.Getenv(nestedRootEnv); root != "" {
		var out, errOut strings.Builder
		d := osDeps()
		d.stdout, d.stderr, d.stdin = &out, &errOut, strings.NewReader("")
		if code := run(context.Background(), []string{"--no-wait", "--name", "qa-nested", "--root", root, "--", "true"}, d); code != 0 {
			t.Fatalf("the nested run: exit %d, stderr %q", code, errOut.String())
		}
		return
	}
	root := t.TempDir()
	if res, err := (proc.OS{}).Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q", root}}); err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	d := osDeps()
	d.stdout, d.stderr, d.stdin = &out, &errOut, strings.NewReader("")
	nested := `exec env -i PATH="$PATH" ` + nestedRootEnv + `="$1" "$0" -test.run='^TestANestedRunInheritsTheRealLock$'`
	code := run(context.Background(), []string{"--name", "qa-go-qa", "--root", root, "--", "sh", "-c", nested, self, root}, d)
	if code != 0 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out.String(), errOut.String())
	}
	if strings.Contains(errOut.String(), "waiting for") {
		t.Fatalf("the nested run waited for its own ancestor: %q", errOut.String())
	}
	if !strings.Contains(out.String(), "PASS") {
		t.Fatalf("the nested run did not run its test: %s", out.String())
	}
}
