package ccclaude

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// checkout is a temporary checkout holding the named files under .claude/ccy/ (an executable
// launcher, a supervisor script), as cc's working directory.
func checkout(t *testing.T, launcher, script bool) string {
	t.Helper()
	dir := t.TempDir()
	ccy := filepath.Join(dir, ".claude", "ccy")
	if err := os.MkdirAll(ccy, 0o700); err != nil {
		t.Fatal(err)
	}
	if launcher {
		if err := os.WriteFile(filepath.Join(ccy, "claude-supervise"), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if script {
		if err := os.WriteFile(filepath.Join(ccy, "claude-supervise.py"), []byte("pass\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// interactive is a world whose stdin and stdout are terminals, in dir.
func interactive(t *testing.T, dir string) *world {
	t.Helper()
	w := newWorld(t)
	w.tty = true
	w.dir = dir
	return w
}

// C9: an interactive session runs under the checkout's supervisor launcher, armed, with every
// argument and C2's defaults reaching claude through it.
func TestAnInteractiveSessionRunsUnderTheSupervisorLauncher(t *testing.T) {
	dir := checkout(t, true, true)
	w := interactive(t, dir)
	if code := w.run("--resume", "abc"); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.stderr.String())
	}
	c := w.only(t)
	launcher := filepath.Join(dir, SupervisorLauncher)
	if c.Name != launcher || !slices.Equal(c.Args, []string{"--arm", "--", "claude", "--resume", "abc"}) {
		t.Errorf("exec'd %q", c.Line())
	}
	for _, d := range Defaults {
		if !slices.Contains(c.Env, d.Name+"="+d.Value) {
			t.Errorf("env %q, want C2's %s", c.Env, d.Name)
		}
	}
	if !strings.Contains(w.stderr.String(), "Supervisor: on") || !strings.Contains(w.stderr.String(), NoSupervisorVar+"=1") {
		t.Errorf("stderr %q, want the supervisor announced with its opt-out", w.stderr.String())
	}
}

// C9: the wrapper form (C7) is wrapped the same way.
func TestTheWrapperFormRunsUnderTheSupervisor(t *testing.T) {
	dir := checkout(t, true, true)
	w := interactive(t, dir)
	w.run("--", "claude", "-x")
	c := w.only(t)
	if c.Name != filepath.Join(dir, SupervisorLauncher) || !slices.Equal(c.Args, []string{"--arm", "--", "claude", "-x"}) {
		t.Errorf("exec'd %q", c.Line())
	}
}

// C9: a checkout from before the daemon's launcher has the script alone, run by python3.
func TestAScriptWithoutTheLauncherRunsUnderPython(t *testing.T) {
	dir := checkout(t, false, true)
	w := interactive(t, dir)
	w.run("-x")
	c := w.only(t)
	script := filepath.Join(dir, SupervisorScript)
	if c.Name != "python3" || !slices.Equal(c.Args, []string{script, "--arm", "--", "claude", "-x"}) {
		t.Errorf("exec'd %q", c.Line())
	}
}

// C10: CCY_NO_SUPERVISOR=1 opts out, as it does for ccy, and says so.
func TestNoSupervisorOptsOut(t *testing.T) {
	w := interactive(t, checkout(t, true, true))
	w.env[NoSupervisorVar] = "1"
	w.run("-x")
	c := w.only(t)
	if c.Name != "claude" || !slices.Equal(c.Args, []string{"-x"}) {
		t.Errorf("exec'd %q", c.Line())
	}
	if !strings.Contains(w.stderr.String(), "Supervisor: off ("+NoSupervisorVar+"=1)") {
		t.Errorf("stderr %q", w.stderr.String())
	}
}

// C11: a checkout with no supervisor starts claude unwrapped, and says what is missing.
func TestACheckoutWithoutASupervisorSaysSo(t *testing.T) {
	dir := checkout(t, false, false)
	w := interactive(t, dir)
	w.run()
	if c := w.only(t); c.Name != "claude" {
		t.Errorf("exec'd %q", c.Line())
	}
	if !strings.Contains(w.stderr.String(), "Supervisor: not present at "+filepath.Join(dir, SupervisorLauncher)) {
		t.Errorf("stderr %q", w.stderr.String())
	}
}

// C9: a launcher that is not executable is not run; the script beside it is.
func TestANonExecutableLauncherIsNotRun(t *testing.T) {
	dir := checkout(t, true, true)
	if err := os.Chmod(filepath.Join(dir, SupervisorLauncher), 0o600); err != nil {
		t.Fatal(err)
	}
	w := interactive(t, dir)
	w.run()
	if c := w.only(t); c.Name != "python3" {
		t.Errorf("exec'd %q", c.Line())
	}
}

// C9: a launcher that cannot be looked at (here a link to itself) fails, naming it, and starts
// nothing: it is never taken for one that is not there.
func TestAnUnreadableLauncherFails(t *testing.T) {
	dir := checkout(t, false, true)
	launcher := filepath.Join(dir, SupervisorLauncher)
	if err := os.Symlink(launcher, launcher); err != nil {
		t.Fatal(err)
	}
	w := interactive(t, dir)
	if code := w.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if len(w.fake.Execs()) != 0 || !strings.Contains(w.stderr.String(), launcher) || !strings.Contains(w.stderr.String(), NoSupervisorVar+"=1") {
		t.Errorf("execs %v, stderr %q", w.fake.Execs(), w.stderr.String())
	}
}

// C12: a claude whose stdin or stdout is not a terminal (run.bash captures one) is never
// wrapped: the supervisor's pseudo-terminal would sit between claude and the capture.
func TestANonInteractiveRunIsNeverWrapped(t *testing.T) {
	w := newWorld(t)
	w.dir = checkout(t, true, true)
	w.run("-p", "hello")
	if c := w.only(t); c.Name != "claude" || w.stderr.Len() != 0 {
		t.Errorf("exec'd %q, stderr %q", c.Line(), w.stderr.String())
	}
}

// C13 (issue lts-agentic-ccy#120): the command cc-claude builds for an interactive session,
// run for real around a stand-in claude, with this repository's own supervisor (the one the
// hooks daemon deploys). The stand-in writes the daemon's context sidecar for its session as
// red (the daemon's COMPACT NOW) and records what reaches its terminal: the supervisor must
// type /compact into it. The stand-in bounds the wait and exits 0 once it has seen /compact.
func TestTheSupervisorCompactsOnTheDaemonSignal(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir := checkout(t, false, false)
	for _, name := range []string{SupervisorLauncher, SupervisorScript} {
		raw, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	sidecars := filepath.Join(dir, ".claude", "hooks-daemon", "untracked", "context-sidecar")
	if err := os.MkdirAll(sidecars, 0o700); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	stand, err := os.ReadFile(filepath.Join("testdata", "claude"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), stand, 0o700); err != nil {
		t.Fatal(err)
	}

	w := interactive(t, dir)
	if code := w.run(); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.stderr.String())
	}
	c := w.only(t)
	log := filepath.Join(t.TempDir(), "typed")
	c.Dir = dir
	c.Env = append(c.Env,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CLAUDE_CODE_SESSION_ID=cc-supervise-test",
		"STAND_IN_TYPED="+log,
		"STAND_IN_SIDECAR="+filepath.Join(sidecars, "cc-supervise-test.json"),
	)
	stdin, keep, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := keep.Close(); err != nil {
			t.Error(err)
		}
	}()
	var out, errOut bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = stdin, &out, &errOut
	child, err := execx.OS{}.Start(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	status, err := child.Wait()
	if err != nil {
		t.Fatal(err)
	}
	typed, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if status.Code != 0 || !bytes.Contains(typed, []byte("/compact")) {
		t.Errorf("exit %d; the stand-in claude was typed %q\nstdout %q\nstderr %q", status.Code, typed, out.String(), errOut.String())
	}
}
