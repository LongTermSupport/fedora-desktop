package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// runWorld is a scratch git repository (the root) plus a separate scripts directory carrying
// the real tables, a fake gate table with two suites, and stub gates.
type runWorld struct {
	t       *testing.T
	root    string
	scripts string
	runner  *scriptedRunner
	out     strings.Builder
	errOut  strings.Builder
	missing map[string]bool
	env     map[string]string
	lock    lockRecorder
}

func newRunWorld(t *testing.T) *runWorld {
	t.Helper()
	w := &runWorld{t: t, root: scratchRepo(t), scripts: filepath.Join(t.TempDir(), "scripts"), runner: &scriptedRunner{replies: map[string]proc.Result{}, vcs: true, semgrepReport: true, mask: machineUmask}, missing: map[string]bool{}, env: map[string]string{}}
	for _, name := range []string{"qa-routing.tsv", "qa-trees.tsv"} {
		writeFile(t, w.scripts, name, readReal(t, name))
	}
	writeFile(t, w.scripts, "qa-gates.tsv", "gate\tone\tscripts/test-one.bash\tone failed\tcount\ngate\ttwo\tscripts/test-two.bash\ttwo failed\tcount\n")
	writeFile(t, w.scripts, "test-one.bash", "#!/usr/bin/bash\nkept.bash\n")
	writeFile(t, w.scripts, "test-two.bash", "#!/usr/bin/bash\nkept.bash\n")
	writeFile(t, w.scripts, "go-binary-suites.tsv", "frz\tqa-go\n")
	writeFile(t, w.scripts, "bash-limits.allowlist", "# none\n")
	for _, suite := range []string{"test-one.bash", "test-two.bash"} {
		w.runner.replies["bash "+filepath.Join(w.scripts, suite)] = proc.Result{Stdout: "passed: 1 failed: 0\n"}
	}
	// A local run remembers suite passes; each world keeps its own store.
	w.env["QA_SUITE_PASSES"] = filepath.Join(t.TempDir(), "suite-passes")
	return w
}

func (w *runWorld) main(args ...string) ExitCode {
	w.t.Helper()
	w.out.Reset()
	w.errOut.Reset()
	env := Env{
		Getenv: func(k string) string { return w.env[k] },
		Stdout: &w.out,
		Stderr: &w.errOut,
		Runner: w.runner,
		LookPath: func(tool string) error {
			if w.missing[tool] {
				return &exec.Error{Name: tool, Err: exec.ErrNotFound}
			}
			return nil
		},
		Cwd:   w.root,
		Lock:  w.lock.take(func() int { return len(w.runner.calls) }),
		Umask: w.runner.setUmask,
	}
	return Main(context.Background(), append([]string{"--scripts", w.scripts, "--root", w.root}, args...), env)
}

// changeKept makes kept.bash a changed shell file in the scratch repository.
func (w *runWorld) changeKept() {
	writeFile(w.t, w.root, "kept.bash", "#!/usr/bin/bash\n: changed\n")
}

func lines(s string) []string {
	return strings.Split(strings.TrimRight(s, "\n"), "\n")
}

func TestAllChecksPassPrintsTheContractLines(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-one.bash")] = proc.Result{Stdout: "case\npassed: 12 failed: 0\n"}
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-two.bash")] = proc.Result{Stdout: "passed: 3 failed: 0\n"}
	if code := w.main(); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	want := []string{
		"plan: 1 changed file(s) vs HEAD",
		"check toolchain",
		"check bash-syntax: kept.bash",
		"check shellcheck: kept.bash",
		"check shell-directives: kept.bash",
		"check semgrep: kept.bash",
		"check ready-wait-files: kept.bash",
		"check go",
		"check bash-limits",
		"check download-fail",
		"check proc-read-shell",
		"check argv-leak",
		"check gh-poll",
		"check secret-screen",
		"check temp-exclusive",
		"check prompt-git",
		"check hidden-bindings",
		"check lxc-attach-streams",
		"check gitleaks",
		"check nested-scratch",
		"check hooks-path",
		"suite scripts/test-one.bash: names kept.bash",
		"suite scripts/test-two.bash: names kept.bash",
		"✓ toolchain: QA tool versions match .qa-versions",
		"✓ bash-syntax: 1 file(s)",
		"✓ shellcheck: 1 file(s)",
		"✓ shell-directives: 1 file(s)",
		"✓ semgrep: 1 file(s)",
		"✓ ready-wait-files: 1 file(s)",
		"✓ go: go-qa, both modules (diff mode on a git change)",
		"✓ bash-limits: whole gate (tooling is Go; allowlist ratchet)",
		"✓ download-fail: whole gate (every download that is run, piped or unpacked fails on an HTTP error)",
		"✓ proc-read-shell: whole gate (every shell read of a process's file has its status taken)",
		"✓ argv-leak: secret-in-argv rules, 1 changed file(s) (CI runs it whole)",
		"✓ gh-poll: github-poll-too-often rule, 1 changed file(s) (CI runs it whole)",
		"✓ secret-screen: secret-on-normal-screen rules, 1 changed file(s) (CI runs it whole)",
		"✓ temp-exclusive: temp-not-exclusive rules, 1 changed file(s) (CI runs it whole)",
		"✓ prompt-git: host-prompt-git-unhardened rule, 1 changed file(s) (CI runs it whole)",
		"✓ hidden-bindings: whole gate (no action reachable only by a key)",
		"✓ lxc-attach-streams: whole gate (no command reaching lxc-attach has a standard stream on a file)",
		"✓ gitleaks: whole gate (no secret gitleaks finds in what a commit would carry)",
		"✓ nested-scratch: whole gate (no tracked path with an untracked/ segment, no tracked file over 5 MiB)",
		"✓ hooks-path: whole gate (core.hooksPath runs this checkout's scripts/git-hooks; local runs only)",
		"✓ suite test-one.bash: passed: 12 (names kept.bash)",
		"✓ suite test-two.bash: passed: 3 (names kept.bash)",
		"✓ qa-changed passed: 1 changed file(s). To land it, push the commit to ci/<topic>: CI's pass there lets a protected branch move (CLAUDE/QA.md#push-without-qa-verdict).",
	}
	if got := lines(w.out.String()); !reflect.DeepEqual(got, want) {
		t.Fatalf("stdout:\n%s", strings.Join(got, "\n"))
	}
	if w.errOut.String() != "" {
		t.Fatalf("stderr: %q", w.errOut.String())
	}
}

func TestChecksRunInOrderAndEveryOneRunsAfterAFailure(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["shellcheck"] = proc.Result{Stdout: "SC2086 bad\n", Code: 1}
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-one.bash")] = proc.Result{Stdout: "passed: 5\n"}
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-two.bash")] = proc.Result{Stdout: "boom\n", Stderr: "", Code: 1}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	out := w.out.String()
	for _, want := range []string{
		"✗ shellcheck: 1 file(s)\n",
		"✓ semgrep: 1 file(s)\n",
		"✓ bash-limits:",
		"✓ suite test-one.bash: passed: 5 (names kept.bash)\n",
		"✗ suite test-two.bash: (names kept.bash)\n",
		"✗ qa-changed FAILED: shellcheck suite test-two.bash\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "qa-changed passed") {
		t.Fatal("a failed run must not print the pass line")
	}
	// A CI log merges stdout and stderr in arrival order, not write order, so a failed check's
	// detail must share its ✗ line's stream to read directly under it (issue #660).
	for _, want := range []string{
		"✗ shellcheck: 1 file(s)\nSC2086 bad\n",
		"✗ suite test-two.bash: (names kept.bash)\nboom\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks the failed check's detail under its line %q:\n%s", want, out)
		}
	}
	if strings.Contains(w.errOut.String(), "SC2086") || strings.Contains(w.errOut.String(), "boom") {
		t.Fatalf("a failed check's detail is not split from its line onto stderr: %q", w.errOut.String())
	}
	argv := w.runner.argv()
	if idx(argv, "shellcheck") > idx(argv, "bash "+filepath.Join(w.scripts, "qa-bash-limits.bash")) {
		t.Fatalf("order: %v", argv)
	}
}

func nonVCS(calls []proc.Cmd) int {
	n := 0
	for _, c := range calls {
		if c.Argv[0] != "gi"+"t" {
			n++
		}
	}
	return n
}

func idx(list []string, prefix string) int {
	for i, s := range list {
		if strings.HasPrefix(s, prefix) {
			return i
		}
	}
	return -1
}

func TestAGateThatCannotRunIsNotAnOrdinaryFailure(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash "+filepath.Join(w.scripts, "qa-bash-limits.bash")] = proc.Result{Stdout: "no go\n", Code: 2}
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
	out := w.out.String()
	if !strings.Contains(out, "✗ bash-limits: whole gate (tooling is Go; allowlist ratchet) — could not run (exit 2)\n") || !strings.Contains(out, "✗ qa-changed FAILED: bash-limits\n") {
		t.Fatalf("stdout:\n%s", out)
	}
	// A failed check outranks a check that could not run.
	w.runner.replies["shellcheck"] = proc.Result{Code: 1}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("a failure outranks cannot-run: exit %d", code)
	}
	if !strings.Contains(w.out.String(), "✗ qa-changed FAILED: shellcheck bash-limits\n") {
		t.Fatalf("both are listed:\n%s", w.out.String())
	}
}

// The reasons a suite was picked are listed in the order of the changed files, not sorted by
// the text that matched (the bash sorted by matched text; SPEC-qa-changed.md B27). Here the
// matched text sorts a.bash before b.bash, but the changed files sort b.bash before dir/a.bash.
func TestSuiteReasonsFollowTheOrderOfTheChangedFiles(t *testing.T) {
	w := newRunWorld(t)
	writeFile(t, w.scripts, "test-one.bash", "#!/usr/bin/bash\nb.bash a.bash\n")
	writeFile(t, w.root, "b.bash", "#!/usr/bin/bash\n")
	writeFile(t, w.root, "dir/a.bash", "#!/usr/bin/bash\n")
	if code := w.main("--plan"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	want := "suite scripts/test-one.bash: names b.bash; names dir/a.bash\n"
	if !strings.Contains(w.out.String(), want) {
		t.Fatalf("want %q in:\n%s", want, w.out.String())
	}
}

// A suite whose harness died before its summary can still exit 0; with no case count it has
// proved nothing, so it is "could not run", never a pass (SPEC-qa-changed.md B29).
func TestASuiteThatExitsZeroWithoutACaseCountCouldNotRun(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-one.bash")] = proc.Result{Stdout: "set up, then nothing\n"}
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-two.bash")] = proc.Result{Stdout: "passed: 3 failed: 0\n"}
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d", code, ExitCannotRun)
	}
	out := w.out.String()
	for _, want := range []string{
		"✗ suite test-one.bash: (names kept.bash) — could not run (exit 2)\n",
		"✓ suite test-two.bash: passed: 3 (names kept.bash)\n",
		"✗ qa-changed FAILED: suite test-one.bash\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "printed no 'passed: <n>' line") || !strings.Contains(out, "set up, then nothing") {
		t.Fatalf("stdout must say why and keep the output:\n%s", out)
	}
}

// A suite that counted no cases ran nothing: also could not run (SPEC-qa-changed.md B31).
func TestASuiteThatCountedZeroCasesCouldNotRun(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-one.bash")] = proc.Result{Stdout: "passed: 0 failed: 0\n"}
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-two.bash")] = proc.Result{Stdout: "passed: 3 failed: 0\n"}
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d", code, ExitCannotRun)
	}
	if !strings.Contains(w.out.String(), "✗ suite test-one.bash: (names kept.bash) — could not run (exit 2)\n") {
		t.Fatalf("stdout:\n%s", w.out.String())
	}
	if !strings.Contains(w.out.String(), "counted 0 passed cases") {
		t.Fatalf("stdout must say why:\n%s", w.out.String())
	}
}

// A count line that reports failures is a failed suite although it exited 0 (B32).
func TestASuiteWhoseCountLineReportsFailuresFailsDespiteExitZero(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-one.bash")] = proc.Result{Stdout: "passed: 3 failed: 2\n"}
	w.runner.replies["bash "+filepath.Join(w.scripts, "test-two.bash")] = proc.Result{Stdout: "passed: 3 failed: 0\n"}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("exit %d, want %d", code, ExitFailed)
	}
	out := w.out.String()
	if !strings.Contains(out, "✗ suite test-one.bash: (names kept.bash)\n") || !strings.Contains(out, "✗ qa-changed FAILED: suite test-one.bash\n") {
		t.Fatalf("stdout:\n%s", out)
	}
	if !strings.Contains(out, "2 failed") {
		t.Fatalf("stdout must say why:\n%s", out)
	}
}

// A tool that exited 0 but left a child holding its output open is a failure that keeps the
// output it wrote and says what it left behind.
func TestACheckThatLeavesAChildBehindFailsAndKeepsItsOutput(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash -n"] = proc.Result{Stdout: "captured\n", Leftover: true}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.out.String(), "captured\n") || !strings.Contains(w.out.String(), "left a process running") {
		t.Fatalf("stdout:\n%s", w.out.String())
	}
}

func TestAnExitOf2FromAPlainToolIsAFailureNotACannotRun(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash -n"] = proc.Result{Stdout: "syntax error\n", Code: 2}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
}

func TestACheckThatOutlivesItsTimeoutIsKilledAndReported(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.env["QA_CHANGED_TIMEOUT"] = "50ms"
	w.runner.onRun = func(ctx context.Context, c proc.Cmd) {
		if len(c.Argv) > 1 && strings.HasSuffix(c.Argv[1], "qa-toolchain.bash") {
			<-ctx.Done()
		}
	}
	// In the bubble the 50 ms pass only once every check is blocked, so the toolchain check that
	// waits on its context is the one that times out, however loaded the host.
	// A check cut off at its limit did not fail; it could not judge (#625): exit 2, and the line
	// names the way to judge it, with no limit.
	synctest.Test(t, func(t *testing.T) {
		if code := w.main(); code != ExitCannotRun {
			t.Fatalf("exit %d, want %d (could not judge)", code, ExitCannotRun)
		}
	})
	out := w.out.String()
	want := "✗ toolchain: QA tool versions match .qa-versions — timed out after 50ms, so it could not judge (not a failure); run again with QA_CHANGED_TIMEOUT=0 for no limit\n"
	if !strings.Contains(out, want) || !strings.Contains(out, "✓ shellcheck") {
		t.Fatalf("stdout:\n%s", out)
	}
}

// A check that failed outranks one that timed out, as it outranks one that could not run.
func TestAFailureOutranksATimeout(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.env["QA_CHANGED_TIMEOUT"] = "50ms"
	w.runner.onRun = func(ctx context.Context, c proc.Cmd) {
		if len(c.Argv) > 1 && strings.HasSuffix(c.Argv[1], "qa-toolchain.bash") {
			<-ctx.Done()
		}
	}
	w.runner.replies["shellcheck"] = proc.Result{Stdout: "SC2086 bad\n", Code: 1}
	synctest.Test(t, func(t *testing.T) {
		if code := w.main(); code != ExitFailed {
			t.Fatalf("exit %d, want %d (a failure outranks a timeout)", code, ExitFailed)
		}
	})
}

// A semgrep that was killed at the timeout wrote no report; reading the missing report would add
// a second, misleading error to the timeout line.
func TestAKilledSemgrepDoesNotAlsoComplainAboutItsReport(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.semgrepReport = false
	w.runner.replies["semgrep"] = proc.Result{Code: -1, TimedOut: true}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(w.errOut.String(), "cannot read semgrep's report") {
		t.Fatalf("stderr: %q", w.errOut.String())
	}
}

func TestZeroDisablesTheTimeout(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.env["QA_CHANGED_TIMEOUT"] = "0"
	w.runner.onRun = func(ctx context.Context, _ proc.Cmd) {
		if _, hasDeadline := ctx.Deadline(); hasDeadline {
			t.Error("a deadline was set")
		}
	}
	if code := w.main(); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
}

func TestInterruptStopsTheRunAndKeepsTheStatus(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	ctx, cancel := context.WithCancel(context.Background())
	w.runner.onRun = func(_ context.Context, c proc.Cmd) {
		if c.Argv[0] != "gi"+"t" {
			cancel()
		}
	}
	env := Env{Getenv: func(string) string { return "" }, Stdout: &w.out, Stderr: &w.errOut, Runner: w.runner, LookPath: func(string) error { return nil }, Lock: freeLock, Umask: keepUmask}
	code := Main(ctx, []string{"--scripts", w.scripts, "--root", w.root}, env)
	if code != ExitInterrupted {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(w.out.String(), "qa-changed passed") || strings.Contains(w.out.String(), "✓ shellcheck") {
		t.Fatalf("the run went on after the interrupt:\n%s", w.out.String())
	}
}

func TestPreflightNamesTheFirstMissingToolBeforeAnyCheckRuns(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.missing["shellcheck"] = true
	w.missing["semgrep"] = true
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
	want := "ERROR: shellcheck not found — a planned check needs it.\n  Deploy it: ansible-playbook playbooks/imports/play-devtools.yml\n  Do NOT install it by hand.\n"
	if w.errOut.String() != want {
		t.Fatalf("stderr %q", w.errOut.String())
	}
	if nonVCS(w.runner.calls) > 0 || strings.Contains(w.out.String(), "✓") {
		t.Fatalf("a check ran before the preflight finished: %v", w.runner.argv())
	}
	if !strings.Contains(w.out.String(), "check shellcheck: kept.bash") {
		t.Fatal("the plan is printed before the preflight")
	}
}

func TestPreflightKnowsEveryToolAChecksNeeds(t *testing.T) {
	cases := map[string]string{
		"semgrep":          "play-python.yml",
		"ruff":             "play-python.yml",
		"ansible-playbook": "sudo dnf install ansible",
		"node":             "play-nvm-install.yml",
		"python3":          "play-python.yml",
		"go":               "play-golang.yml",
		"bash":             "bash",
	}
	for tool, fix := range cases {
		var stderr strings.Builder
		s := &session{env: Env{LookPath: func(name string) error {
			if name == tool {
				return &exec.Error{Name: name, Err: exec.ErrNotFound}
			}
			return nil
		}, Stderr: &stderr}, root: t.TempDir(), plan: &plan{checks: map[string]*checkPlan{}}}
		for _, d := range checkDefs {
			if d.id != "eslint" {
				s.plan.add(d.id, "x", "")
			}
		}
		err := s.preflight()
		if err == nil {
			t.Errorf("%s: not flagged", tool)
			continue
		}
		if !strings.Contains(stderr.String(), "ERROR: "+tool+" not found") || !strings.Contains(stderr.String(), fix) {
			t.Errorf("%s: %q", tool, stderr.String())
		}
	}
}

func TestPreflightAToolThatCannotBeLookedForIsNotSaidToBeMissing(t *testing.T) {
	var stderr strings.Builder
	s := &session{env: Env{LookPath: func(name string) error {
		if name == "shellcheck" {
			return fmt.Errorf("%s: %w", name, fs.ErrPermission)
		}
		return nil
	}, Stderr: &stderr}, root: t.TempDir(), plan: &plan{checks: map[string]*checkPlan{}}}
	for _, d := range checkDefs {
		if d.id != "eslint" {
			s.plan.add(d.id, "x", "")
		}
	}
	err := s.preflight()
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err %v", err)
	}
	if !strings.Contains(stderr.String(), "ERROR: could not look for shellcheck") || strings.Contains(stderr.String(), "not found") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestPreflightEslintThatCannotBeLookedAtIsReportedWithItsCause(t *testing.T) {
	var stderr strings.Builder
	s := &session{env: Env{LookPath: func(string) error { return nil }, Stderr: &stderr}, root: t.TempDir(), plan: &plan{checks: map[string]*checkPlan{}}}
	s.plan.add("eslint", "extensions/a/x.js", "extensions")
	bin := filepath.Join(s.root, "extensions", "node_modules", ".bin", "eslint")
	if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, bin); err != nil {
		t.Fatal(err)
	}
	err := s.preflight()
	if err == nil || !errors.Is(err, syscall.ELOOP) || strings.Contains(stderr.String(), "is not set up") || !strings.Contains(stderr.String(), "cannot be looked at") {
		t.Fatalf("%v %q", err, stderr.String())
	}
}

func TestPreflightEslintIsAPathUnderExtensions(t *testing.T) {
	var stderr strings.Builder
	s := &session{env: Env{LookPath: func(string) error { return nil }, Stderr: &stderr}, root: t.TempDir(), plan: &plan{checks: map[string]*checkPlan{}}}
	s.plan.add("eslint", "extensions/a/x.js", "extensions")
	if err := s.preflight(); err == nil || stderr.String() != "ERROR: eslint for extensions/ is not set up (cd extensions && npm ci).\n" {
		t.Fatalf("%v %q", err, stderr.String())
	}
	bin := filepath.Join(s.root, "extensions", "node_modules", ".bin", "eslint")
	if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.preflight(); err == nil {
		t.Fatal("a file that is not executable is not set up")
	}
	if err := os.Chmod(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.preflight(); err != nil {
		t.Fatalf("an executable eslint: %v", err)
	}
}

func TestPlanOnlyRunsNothingAndNeedsNoTools(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.missing["shellcheck"] = true
	before := len(w.runner.calls)
	if code := w.main("--plan"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	if strings.Contains(w.out.String(), "✓") || strings.Contains(w.out.String(), "passed:") {
		t.Fatalf("--plan ran something:\n%s", w.out.String())
	}
	for _, c := range w.runner.calls[before:] {
		if c.Argv[0] != "git" && c.Argv[0] != "go" {
			t.Fatalf("--plan started %v", c.Argv)
		}
	}
}

func TestPlanListsSkippedNotesAndUncovered(t *testing.T) {
	w := newRunWorld(t)
	writeFile(t, w.root, "untracked/x.js", "x\n")
	writeFile(t, w.root, "helpers/a/lonely.py", "x = 1\n")
	writeFile(t, w.root, "misc/other.txt", "x\n")
	writeFile(t, w.root, "kept.bash", "#!/usr/bin/bash\n: changed\n")
	if code := w.main("--plan"); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	got := lines(w.out.String())
	for _, want := range []string{
		"skipped (excluded tree): untracked/x.js",
		"note: helpers/a/lonely.py: no mirrored unit test (tests/helpers/a/test_lonely.py)",
		"⚠ no check validates the content of: misc/other.txt",
	} {
		if !contains(got, want) {
			t.Errorf("plan lacks %q:\n%s", want, w.out.String())
		}
	}
}

// A file with checks planned for it but no check of its content must not read as "nothing
// checks this change" (issue 580): the warning says what is missing.
func TestUncoveredWarningSaysNoCheckValidatesTheContent(t *testing.T) {
	w := newRunWorld(t)
	writeFile(t, w.root, "misc/other.txt", "x\n")
	if code := w.main("--plan"); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	got := lines(w.out.String())
	if !contains(got, "⚠ no check validates the content of: misc/other.txt") {
		t.Errorf("plan lacks the content warning:\n%s", w.out.String())
	}
	if strings.Contains(w.out.String(), "not covered by qa-changed:") {
		t.Errorf("the contradictory wording remains:\n%s", w.out.String())
	}
}

func contains(list []string, want string) bool {
	return idx(list, want) >= 0
}

func TestUncoveredFilesWarnWithoutChangingTheStatus(t *testing.T) {
	w := newRunWorld(t)
	writeFile(t, w.root, "misc/other.txt", "x\n")
	if code := w.main(); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	out := w.out.String()
	if !strings.Contains(out, "⚠ no check validates the content of 1 changed file(s) — qa-all.bash is the only check of it\n") || strings.Contains(out, "not covered by qa-changed") || !strings.Contains(out, "✓ qa-changed passed: 1 changed file(s).") {
		t.Fatalf("stdout:\n%s", out)
	}
}

// protectF44 commits the real branch policy and makes origin/F44 point at HEAD, so the
// repository is built on that protected line with nothing ahead of it.
func (w *runWorld) protectF44() {
	w.t.Helper()
	writeFile(w.t, w.root, "scripts/branch-policy.toml", readReal(w.t, "branch-policy.toml"))
	gitIn(w.t, w.root, "add", "-A")
	gitIn(w.t, w.root, "commit", "-q", "-m", "policy")
	gitIn(w.t, w.root, "update-ref", "refs/remotes/origin/F44", "HEAD")
}

// commitWork commits a change, the state an agent is in when it runs qa-changed after committing.
func (w *runWorld) commitWork() {
	w.t.Helper()
	w.changeKept()
	gitIn(w.t, w.root, "add", "-A")
	gitIn(w.t, w.root, "commit", "-q", "-m", "work")
}

func TestNothingChangedIsExitZeroWithTheNoOpLine(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	if code := w.main(); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if w.out.String() != "qa-changed: no changed files (vs HEAD, plus untracked) — nothing to check.\n" {
		t.Fatalf("stdout %q", w.out.String())
	}
}

// Issue #713, go-qa-ci's Q2: a leftover through a runCmd call site that is not a check (here the
// --is-ancestor probe that lets an empty diff pass) fails the run loud. Its 0 alone would have
// said HEAD adds nothing to its line, and "nothing to check" would have passed.
func TestALeftoverInTheEmptyDiffProbeFailsLoudNotGreen(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	w.runner.replies["git merge-base --is-ancestor HEAD"] = proc.Result{Code: 0, Leftover: true}
	if code := w.main(); code == ExitOK {
		t.Fatalf("exit %d: a leftover probe read as a pass\nstdout %q", code, w.out.String())
	}
	if strings.Contains(w.out.String(), "nothing to check") || !strings.Contains(w.errOut.String(), "left a process running") {
		t.Fatalf("stdout %q stderr %q", w.out.String(), w.errOut.String())
	}
}

// Issues 561 and 583: a check that judged nothing must not read as a pass. After a commit the
// default base, HEAD, shows no change, and the work is ahead of the line CI diffs it against.
func TestNothingChangedWithHeadAheadOfItsLineIsNotAPass(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	w.commitWork()
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d; stdout %q", code, ExitCannotRun, w.out.String())
	}
	if strings.Contains(w.out.String(), "nothing to check") || w.out.String() != "" {
		t.Fatalf("stdout %q must not claim a pass", w.out.String())
	}
	for _, want := range []string{"nothing was checked", "--base origin/F44"} {
		if !strings.Contains(w.errOut.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, w.errOut.String())
		}
	}
}

// Issue #719: git rev-parse --verify --quiet exits 1 for a ref that is not there and 128 when
// git itself failed. A git that could not answer is not "no protected line exists on origin".
func TestARevParseThatFailsIsNotALineAbsentOnOrigin(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	w.commitWork()
	w.runner.replies["git rev-parse --verify --quiet refs/remotes/origin/"] = proc.Result{Code: 128, Stderr: "fatal: not a git repository\n"}
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d; stdout %q", code, ExitCannotRun, w.out.String())
	}
	if strings.Contains(w.errOut.String(), "exists on origin") {
		t.Fatalf("a failed git was read as an absent line:\n%s", w.errOut.String())
	}
	if !strings.Contains(w.errOut.String(), "fatal: not a git repository") {
		t.Fatalf("stderr lacks git's own error:\n%s", w.errOut.String())
	}
}

// git merge-base --is-ancestor exits 1 for "not an ancestor" and 128 when it failed: a failure
// is not "HEAD holds commits the line does not".
func TestAMergeBaseThatFailsIsNotHeadAhead(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	w.commitWork()
	w.runner.replies["git merge-base --is-ancestor HEAD refs/remotes/origin/"] = proc.Result{Code: 128, Stderr: "fatal: bad object HEAD\n"}
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d; stdout %q", code, ExitCannotRun, w.out.String())
	}
	if strings.Contains(w.errOut.String(), "HEAD holds commits") || !strings.Contains(w.errOut.String(), "fatal: bad object HEAD") {
		t.Fatalf("a failed git was read as HEAD ahead:\n%s", w.errOut.String())
	}
}

// Issue #718: a git the runner cut short answered nothing, whatever its exit status: a merge-base
// that exited 1 before its leftover was killed is not "HEAD holds commits the line does not", and
// a rev-parse that exited 1 when its bound ran out is not "no such line on origin".
func TestAGitTheRunnerCutShortIsNotAnAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		key  string
		res  proc.Result
		want string
	}{
		"merge-base leftover": {"git merge-base --is-ancestor HEAD refs/remotes/origin/", proc.Result{Code: 1, Leftover: true}, "left a process"},
		"rev-parse timed out": {"git rev-parse --verify --quiet refs/remotes/origin/", proc.Result{Code: 1, TimedOut: true}, "did not finish"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newRunWorld(t)
			w.protectF44()
			w.commitWork()
			w.runner.replies[c.key] = c.res
			if code := w.main(); code != ExitCannotRun {
				t.Fatalf("exit %d, want %d; stdout %q", code, ExitCannotRun, w.out.String())
			}
			stderr := w.errOut.String()
			if strings.Contains(stderr, "HEAD holds commits") || strings.Contains(stderr, "exists on origin") || !strings.Contains(stderr, c.want) {
				t.Fatalf("a cut-short git was read as an answer:\n%s", stderr)
			}
		})
	}
}

// A tool the runner cut short at its own bound, with no check timeout, failed its check whatever
// its exit status, and keeps the output it wrote.
func TestACheckTheRunnerTimedOutFailsAndKeepsItsOutput(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	w.runner.replies["bash -n"] = proc.Result{Stdout: "captured\n", TimedOut: true}
	if code := w.main(); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.out.String(), "captured\n") || !strings.Contains(w.out.String(), "did not finish within its bound") {
		t.Fatalf("stdout:\n%s", w.out.String())
	}
}

func TestNothingChangedWithHeadBehindItsLineIsStillTheNoOp(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	gitIn(t, w.root, "commit", "-q", "--allow-empty", "-m", "the line moves on")
	gitIn(t, w.root, "update-ref", "refs/remotes/origin/F44", "HEAD")
	gitIn(t, w.root, "reset", "-q", "--hard", "HEAD~1")
	if code := w.main(); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
}

func TestABaseGivenOnPurposeKeepsTheQuietNoOp(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	w.commitWork()
	if code := w.main("--base", "HEAD"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
}

// Issue 675: once the line moves past the commit a branch split from, a diff against the line
// itself also holds the line's new changes, reversed, and judged them as the branch's own. The
// base is where the branch split from it, and the plan line says so.
func TestABaseThatMovedOnJudgesOnlyTheBranchsOwnChanges(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	gitIn(t, w.root, "switch", "-q", "-c", "work")
	fork := strings.TrimSpace(gitIn(t, w.root, "rev-parse", "HEAD"))
	w.commitWork()
	gitIn(t, w.root, "switch", "-q", "--detach", fork)
	writeFile(t, w.root, "gone.bash", "#!/usr/bin/bash\n: the line changed this\n")
	gitIn(t, w.root, "commit", "-q", "-am", "the line moves on")
	gitIn(t, w.root, "update-ref", "refs/remotes/origin/F44", "HEAD")
	gitIn(t, w.root, "switch", "-q", "work")
	if code := w.main("--plan", "--base", "origin/F44"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	got := lines(w.out.String())
	want := "plan: 1 changed file(s) vs origin/F44, from where this branch split from it (" + fork[:12] + ")"
	if got[0] != want {
		t.Errorf("plan line %q, want %q", got[0], want)
	}
	if strings.Contains(w.out.String(), "gone.bash") {
		t.Errorf("the line's own change was judged as the branch's:\n%s", w.out.String())
	}
}

// The checks that take the base (ccy-version-bump here, and the Go gate, extracted-trees and the
// comments-only rows through the same field) are handed the split commit, never the ref.
func TestABaseThatMovedOnIsTheSplitCommitForEveryCheck(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	gitIn(t, w.root, "switch", "-q", "-c", "work")
	fork := strings.TrimSpace(gitIn(t, w.root, "rev-parse", "HEAD"))
	// A git hook is an image source, so ccy-version-bump is planned for it.
	writeFile(t, w.root, "scripts/git-hooks/h.bash", "#!/usr/bin/bash\n:\n")
	w.commitWork()
	gitIn(t, w.root, "switch", "-q", "--detach", fork)
	writeFile(t, w.root, "gone.bash", "#!/usr/bin/bash\n: the line changed this\n")
	gitIn(t, w.root, "commit", "-q", "-am", "the line moves on")
	gitIn(t, w.root, "update-ref", "refs/remotes/origin/F44", "HEAD")
	gitIn(t, w.root, "switch", "-q", "work")
	w.main("--base", "origin/F44")
	gotBump := false
	for _, c := range w.runner.calls {
		if c.Argv[0] == "git" {
			continue
		}
		if slices.Contains(c.Argv, "origin/F44") {
			t.Errorf("a check was handed the ref, not the split commit: %v", c.Argv)
		}
		if strings.HasSuffix(c.Argv[len(c.Argv)-2], "qa-ccy-version-bump.bash") {
			gotBump = c.Argv[len(c.Argv)-1] == fork
		}
	}
	if !gotBump {
		t.Errorf("ccy-version-bump did not run against the split commit %s:\n%s", fork, w.out.String())
	}
}

// A base that shares no commit with HEAD has no split point to diff from: exit 2, never a pass.
func TestABaseWithNoCommitInCommonIsExitTwo(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	stranger := strings.TrimSpace(gitIn(t, w.root, "commit-tree", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "-m", "unrelated"))
	gitIn(t, w.root, "update-ref", "refs/remotes/origin/stranger", stranger)
	if code := w.main("--plan", "--base", "origin/stranger"); code != ExitCannotRun {
		t.Fatalf("exit %d, stdout %q", code, w.out.String())
	}
	if !strings.Contains(w.errOut.String(), "no commit HEAD shares with it") || w.out.String() != "" {
		t.Fatalf("stderr %q stdout %q", w.errOut.String(), w.out.String())
	}
}

// A base that names no commit is refused before anything is diffed, with git's own words.
func TestABaseThatNamesNoCommitIsExitTwoWithGitsMessage(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	if code := w.main("--plan", "--base", "nosuchref"); code != ExitCannotRun {
		t.Fatalf("exit %d, stdout %q", code, w.out.String())
	}
	if !strings.Contains(w.errOut.String(), "cannot list changed files vs nosuchref") || !strings.Contains(w.errOut.String(), "fatal: Not a valid object name nosuchref") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

// A branch built on the line's tip diffs against the tip itself, and says nothing more.
func TestABaseTheBranchHoldsKeepsItsPlainPlanLine(t *testing.T) {
	w := newRunWorld(t)
	w.protectF44()
	w.commitWork()
	if code := w.main("--plan", "--base", "origin/F44"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	if got := lines(w.out.String())[0]; got != "plan: 1 changed file(s) vs origin/F44" {
		t.Errorf("plan line %q", got)
	}
}

func TestNothingChangedWithNoProtectedLineOnOriginIsNotAPass(t *testing.T) {
	w := newRunWorld(t)
	writeFile(t, w.root, "scripts/branch-policy.toml", readReal(t, "branch-policy.toml"))
	gitIn(t, w.root, "add", "-A")
	gitIn(t, w.root, "commit", "-q", "-m", "policy")
	if code := w.main(); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d", code, ExitCannotRun)
	}
	if !strings.Contains(w.errOut.String(), "no protected line") {
		t.Fatalf("stderr %q", w.errOut.String())
	}
}

func TestAnExplicitListOfMissingFilesIsExit2NotNothingToCheck(t *testing.T) {
	w := newRunWorld(t)
	if code := w.main("--files", "no/such/file.bash"); code != ExitCannotRun {
		t.Fatalf("exit %d, want %d", code, ExitCannotRun)
	}
	if strings.Contains(w.out.String(), "nothing to check") || !strings.Contains(w.errOut.String(), "names no existing file") {
		t.Fatalf("stdout %q stderr %q", w.out.String(), w.errOut.String())
	}
}

func TestExplicitFilesPlanWithoutGitAndWithFlagsAfterThem(t *testing.T) {
	w := newRunWorld(t)
	writeFile(t, w.root, "a.bash", "#!/usr/bin/bash\n")
	if code := w.main("--files", "./a.bash", "a.bash", "--plan"); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	got := lines(w.out.String())
	if got[0] != "plan: 1 changed file(s) (explicit)" || !contains(got, "check bash-syntax: a.bash") {
		t.Fatalf("stdout:\n%s", w.out.String())
	}
	for _, c := range w.runner.calls {
		if c.Argv[0] == "git" && c.Argv[1] == "diff" {
			t.Fatalf("explicit files must not diff: %v", c.Argv)
		}
	}
}

func TestMainRefusesBadInputWithExitTwo(t *testing.T) {
	w := newRunWorld(t)
	cases := map[string]struct {
		args []string
		env  map[string]string
		want string
	}{
		"unknown flag":      {[]string{"--nope"}, nil, "ERROR: unknown argument '--nope'"},
		"base needs a ref":  {[]string{"--base"}, nil, "ERROR: --base needs a ref"},
		"empty files":       {[]string{"--files"}, nil, "ERROR: --files needs at least one file"},
		"bad timeout":       {nil, map[string]string{"QA_CHANGED_TIMEOUT": "soon"}, "QA_CHANGED_TIMEOUT"},
		"file is outside":   {[]string{"--files", "../x"}, nil, "outside the repository"},
		"root not a dir":    {[]string{"--root", "/no/such/dir"}, nil, "ERROR: root /no/such/dir is not a directory"},
		"scripts not found": {[]string{"--scripts", "/no/such/dir"}, nil, "ERROR:"},
	}
	for name, c := range cases {
		w.env = c.env
		if w.env == nil {
			w.env = map[string]string{}
		}
		w.out.Reset()
		w.errOut.Reset()
		env := Env{Getenv: func(k string) string { return w.env[k] }, Stdout: &w.out, Stderr: &w.errOut, Runner: w.runner, LookPath: func(string) error { return nil }, Cwd: w.root, Lock: freeLock, Umask: keepUmask}
		args := append([]string{"--scripts", w.scripts, "--root", w.root}, c.args...)
		if code := Main(context.Background(), args, env); code != ExitCannotRun {
			t.Errorf("%s: exit %d", name, code)
		}
		if !strings.Contains(w.errOut.String(), c.want) {
			t.Errorf("%s: stderr %q", name, w.errOut.String())
		}
	}
}

// A root that cannot be looked at (a symlink loop) is refused with its cause, not as a root that
// is not a directory.
func TestARootThatCannotBeLookedAtIsExitTwoWithItsCause(t *testing.T) {
	w := newRunWorld(t)
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	code := w.main("--scripts", w.scripts, "--root", loop)
	got := w.errOut.String()
	if code != ExitCannotRun || !strings.Contains(got, "cannot be looked at") || !strings.Contains(got, "too many levels of symbolic links") || strings.Contains(got, "is not a directory") {
		t.Fatalf("exit %d, stderr %q", code, got)
	}
}

func TestUsageErrorPrintsTheUsageOnStderrAndHelpOnStdout(t *testing.T) {
	w := newRunWorld(t)
	if code := w.main("--nope"); code != ExitCannotRun || !strings.Contains(w.errOut.String(), "usage: qa-changed") || w.out.String() != "" {
		t.Fatalf("exit %d out %q err %q", code, w.out.String(), w.errOut.String())
	}
	if code := w.main("--help"); code != ExitOK || !strings.HasPrefix(w.out.String(), "usage: qa-changed") || w.errOut.String() != "" {
		t.Fatalf("help: exit %d out %q err %q", code, w.out.String(), w.errOut.String())
	}
}

func TestABadBaseIsExitTwoWithGitsMessage(t *testing.T) {
	w := newRunWorld(t)
	w.runner = &scriptedRunner{replies: map[string]proc.Result{"git diff": {Stderr: "fatal: bad revision 'nosuchref'", Code: 128}}}
	if code := w.main("--base", "nosuchref", "--plan"); code != ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.errOut.String(), "cannot list changed files vs nosuchref") || !strings.Contains(w.errOut.String(), "bad revision") || strings.Contains(w.out.String(), "nothing to check") {
		t.Fatalf("stderr %q stdout %q", w.errOut.String(), w.out.String())
	}
}

func TestDefaultRootAndScriptsDeriveFromEachOther(t *testing.T) {
	w := newRunWorld(t)
	env := Env{Getenv: func(k string) string {
		if k == "QA_CHANGED_ROOT" {
			return w.root
		}
		return ""
	}, Stdout: &w.out, Stderr: &w.errOut, Runner: w.runner, LookPath: func(string) error { return nil }, Cwd: "/elsewhere", Umask: keepUmask}
	if code := Main(context.Background(), []string{"--scripts", w.scripts}, env); code != ExitOK {
		t.Fatalf("QA_CHANGED_ROOT with --scripts: exit %d, %q", code, w.errOut.String())
	}
	root, scripts := resolvePaths(options{}, func(string) string { return "" }, "/work")
	if root != "/work" || scripts != "/work/scripts" {
		t.Fatalf("defaults: %s %s", root, scripts)
	}
	root, scripts = resolvePaths(options{scripts: "/repo/scripts"}, func(string) string { return "" }, "/work")
	if root != "/repo" || scripts != "/repo/scripts" {
		t.Fatalf("from scripts: %s %s", root, scripts)
	}
	root, scripts = resolvePaths(options{root: "/r"}, func(string) string { return "/env" }, "/work")
	if root != "/r" || scripts != "/r/scripts" {
		t.Fatalf("flag beats env: %s %s", root, scripts)
	}
}

func TestRunnerFailureOfACheckIsReportedAsAFailure(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	good := w.runner
	w.runner = &scriptedRunner{}
	broken := &mixedRunner{good: good, bad: "shellcheck"}
	env := Env{Getenv: func(string) string { return "" }, Stdout: &w.out, Stderr: &w.errOut, Runner: broken, LookPath: func(string) error { return nil }, Lock: freeLock, Umask: keepUmask}
	if code := Main(context.Background(), []string{"--scripts", w.scripts, "--root", w.root}, env); code != ExitFailed {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.out.String(), "cannot run shellcheck") {
		t.Fatalf("stdout:\n%s", w.out.String())
	}
}

// It stays serial: it changes the directory of the whole test process, which every other test shares.
func TestRelativeRootAndScriptsBecomeAbsoluteBeforeAnythingRunsElsewhere(t *testing.T) {
	w := newRunWorld(t)
	w.changeKept()
	t.Chdir(filepath.Dir(w.scripts))
	env := Env{Getenv: func(string) string { return "" }, Stdout: &w.out, Stderr: &w.errOut, Runner: w.runner, LookPath: func(string) error { return nil }, Lock: freeLock, Umask: keepUmask}
	if code := Main(context.Background(), []string{"--scripts", "scripts", "--root", w.root}, env); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	for _, c := range w.runner.calls {
		if c.Argv[0] == "semgrep" && !filepath.IsAbs(c.Argv[2]) {
			t.Fatalf("semgrep runs in a scratch directory and was given a relative config: %v", c.Argv)
		}
		if c.Argv[0] == "bash" && c.Argv[1] != "-n" && !filepath.IsAbs(c.Argv[1]) {
			t.Fatalf("a gate script path must be absolute: %v", c.Argv)
		}
	}
}

// mixedRunner fails to start one program and delegates the rest.
type mixedRunner struct {
	good proc.Runner
	bad  string
}

func (m *mixedRunner) Run(ctx context.Context, c proc.Cmd) (proc.Result, error) {
	if c.Argv[0] == m.bad {
		return proc.Result{}, os.ErrPermission
	}
	return m.good.Run(ctx, c)
}
