package ccclaude

import (
	"bytes"
	"encoding/json"
	"errors"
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

// trustFile is a Claude Code config file recording trust in each of dirs, and none in another
// folder, as Claude Code writes it once its trust prompt is accepted.
func trustFile(t *testing.T, dirs ...string) string {
	t.Helper()
	projects := map[string]any{"/elsewhere": map[string]any{"hasTrustDialogAccepted": false}}
	for _, d := range dirs {
		projects[d] = map[string]any{"hasTrustDialogAccepted": true, "allowedTools": []string{}}
	}
	raw, err := json.Marshal(map[string]any{"numStartups": 3, "projects": projects})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), ".claude.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// interactive is a world whose stdin and stdout are terminals, in dir, which Claude Code
// trusts, and whose supervisor script parses.
func interactive(t *testing.T, dir string) *world {
	t.Helper()
	w := newWorld(t)
	w.tty = true
	w.dir = dir
	w.trust = []string{filepath.Join(t.TempDir(), "absent.json"), trustFile(t, dir)}
	w.fake.On([]string{"python3", "-c"}, execx.Result{})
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
	for _, want := range []string{Defaults[0].Name + "=" + Defaults[0].Value, ProjectDirVar + "=" + dir} {
		if !slices.Contains(c.Env, want) {
			t.Errorf("env %q, want %s", c.Env, want)
		}
	}
	probe := w.fake.Calls()
	if len(probe) != 1 || !slices.Contains(probe[0].Args, filepath.Join(dir, SupervisorScript)) {
		t.Errorf("probes %v, want the supervisor script parsed once", probe)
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

// C14: a checkout Claude Code has not been told to trust never runs its supervisor (it is the
// checkout's own code, run on the host before claude's trust prompt): claude starts unwrapped
// and stderr says why and what to do.
func TestAnUntrustedCheckoutRunsNoSupervisor(t *testing.T) {
	dir := checkout(t, true, true)
	w := interactive(t, dir)
	w.trust = []string{trustFile(t, filepath.Join(dir, "sub"))}
	w.run("-x")
	if c := w.only(t); c.Name != "claude" || !slices.Equal(c.Args, []string{"-x"}) {
		t.Errorf("exec'd %q", c.Line())
	}
	if !strings.Contains(w.stderr.String(), "Supervisor: not run") || !strings.Contains(w.stderr.String(), dir) {
		t.Errorf("stderr %q", w.stderr.String())
	}
	if len(w.fake.Calls()) != 0 {
		t.Errorf("probed an untrusted supervisor: %v", w.fake.Calls())
	}
}

// C14: trust recorded for a folder above the checkout covers it; no config file at all is no
// trust.
func TestTrustInAParentCountsAndNoRecordIsNone(t *testing.T) {
	dir := checkout(t, true, true)
	w := interactive(t, dir)
	w.trust = []string{trustFile(t, filepath.Dir(dir))}
	w.run()
	if c := w.only(t); c.Name != filepath.Join(dir, SupervisorLauncher) {
		t.Errorf("parent trusted: exec'd %q", c.Line())
	}
	w = interactive(t, dir)
	w.trust = []string{filepath.Join(t.TempDir(), "absent.json")}
	w.run()
	if c := w.only(t); c.Name != "claude" {
		t.Errorf("no record: exec'd %q", c.Line())
	}
}

// C14: a config file that cannot be read as Claude Code's is exit 1, naming it, and starts
// nothing.
func TestAnUnreadableTrustRecordFails(t *testing.T) {
	dir := checkout(t, true, true)
	w := interactive(t, dir)
	bad := filepath.Join(t.TempDir(), ".claude.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.trust = []string{bad}
	if code := w.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if len(w.fake.Execs()) != 0 || !strings.Contains(w.stderr.String(), bad) {
		t.Errorf("execs %v, stderr %q", w.fake.Execs(), w.stderr.String())
	}
}

// C15: a supervisor script that does not parse fails the launch, as it does for ccy, naming it
// and the opt-out; nothing is started.
func TestASupervisorThatDoesNotParseFails(t *testing.T) {
	dir := checkout(t, true, true)
	w := interactive(t, dir)
	w.fake = &execx.Fake{}
	w.fake.OnError([]string{"python3", "-c"}, errors.New("SyntaxError: invalid syntax"))
	if code := w.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if len(w.fake.Execs()) != 0 || !strings.Contains(w.stderr.String(), "does not parse") || !strings.Contains(w.stderr.String(), NoSupervisorVar+"=1") {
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
// copyFile writes src's bytes at dst, executable.
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o700); err != nil {
		t.Fatal(err)
	}
}

// supervisedCheckout is a checkout holding this repository's own supervisor and the daemon's
// sidecar directory, and a directory holding the stand-in claude.
func supervisedCheckout(t *testing.T) (dir, sidecars, bin string) {
	t.Helper()
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir = checkout(t, false, false)
	for _, name := range []string{SupervisorLauncher, SupervisorScript} {
		copyFile(t, filepath.Join(repo, name), filepath.Join(dir, name))
	}
	sidecars = filepath.Join(dir, ".claude", "hooks-daemon", "untracked", "context-sidecar")
	if err := os.MkdirAll(sidecars, 0o700); err != nil {
		t.Fatal(err)
	}
	bin = t.TempDir()
	copyFile(t, filepath.Join("testdata", "claude"), filepath.Join(bin, "claude"))
	return dir, sidecars, bin
}

func TestTheSupervisorCompactsOnTheDaemonSignal(t *testing.T) {
	dir, sidecars, bin := supervisedCheckout(t)
	w := interactive(t, dir)
	if code := w.run(); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.stderr.String())
	}
	probes := w.fake.Calls()
	if len(probes) != 1 {
		t.Fatalf("probes %v", probes)
	}
	if out, err := execx.Combined(t.Context(), execx.OS{}, probes[0]); err != nil {
		t.Fatalf("the parse probe refuses the real supervisor: %v\n%s", err, out)
	}
	c := w.only(t)
	log := filepath.Join(t.TempDir(), "typed")
	c.Dir = dir
	// The session id reaches only a child of the stand-in, as Claude Code gives it to its tool
	// shells and hooks and not to its own environment: the supervisor must find it there. The
	// test's own CLAUDE_PROJECT_DIR (or CLAUDE_CODE_SESSION_ID) must not leak in: C9 sets the
	// one and nothing here sets the other.
	c.Unset = append(c.Unset, "CLAUDE_CODE_SESSION_ID")
	c.Env = append(c.Env,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"STAND_IN_SESSION=cc-supervise-test",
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
