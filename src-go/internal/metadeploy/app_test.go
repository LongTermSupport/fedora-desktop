package metadeploy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

type run struct {
	code   term.ExitCode
	out    string
	errOut string
	fake   *execx.Fake
	tr     tree
}

func (r run) captureDir() string {
	r.tr.t.Helper()
	dirs, err := filepath.Glob(filepath.Join(r.tr.root, "untracked", "plan-runs", "_meta-deploy", "*"))
	if err != nil || len(dirs) != 1 {
		r.tr.t.Fatalf("capture dirs = %v, %v", dirs, err)
	}
	return dirs[0]
}

// fakeAsker is the batch's sudo password question on a host whose sudo needs one (needs) or not:
// it counts the questions asked and answers with a throwaway value, or fails with err.
type fakeAsker struct {
	needs  bool
	value  string
	err    error
	probes int
	asks   int
}

func (f *fakeAsker) NeedsPassword(context.Context) (bool, error) {
	f.probes++
	return f.needs, nil
}

func (f *fakeAsker) Ask(context.Context) (execx.Secret, error) {
	f.asks++
	if f.err != nil {
		return execx.Secret{}, f.err
	}
	return execx.NewSecret("META_DEPLOY_SUDO_PASSWORD", f.value)
}

func (tr tree) exec(fake *execx.Fake, args ...string) run {
	tr.t.Helper()
	return tr.execAsking(fake, &fakeAsker{}, args...)
}

func (tr tree) execAsking(fake *execx.Fake, asker SudoAsker, args ...string) run {
	tr.t.Helper()
	var out, errOut bytes.Buffer
	env := Env{
		Runner: fake, Stdout: &out, Stderr: &errOut, PlanRoot: tr.planRoot, Sudo: asker,
		Now: func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) },
	}
	code := App{Env: env}.Run(context.Background(), args)
	return run{code: code, out: out.String(), errOut: errOut.String(), fake: fake, tr: tr}
}

func (tr tree) script(rel string) string {
	tr.file(rel, "#!/usr/bin/env bash\n", 0o755)
	return filepath.Join(tr.root, rel)
}

// readRegular reads a file a test found under the capture directory, refusing anything that is not
// a regular file (a named pipe would block the read for ever).
func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.ReadFile(path)
}

func mustContain(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, got)
		}
	}
}

func TestListChangesNothing(t *testing.T) {
	tr := newTree(t)
	tr.list("# why\n00001-demo --flag\n")
	r := tr.exec(&execx.Fake{}, "--list")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.errOut)
	}
	mustContain(t, "stdout", r.out, "1 entry:", "00001-demo --flag", "--list changed nothing")
	if len(r.fake.Calls()) != 0 {
		t.Errorf("--list ran %v", r.fake.Calls())
	}
}

func TestEmptyQueue(t *testing.T) {
	tr := newTree(t)
	tr.list("# nothing\n")
	r := tr.exec(&execx.Fake{})
	mustContain(t, "stdout", r.out, "The queue is empty", "Nothing to run")
	if r.code != term.ExitOK {
		t.Errorf("exit %d", r.code)
	}
}

func TestMissingListIsFatal(t *testing.T) {
	r := newTree(t).exec(&execx.Fake{}, "--list")
	if r.code != term.ExitFailure {
		t.Errorf("exit %d", r.code)
	}
	mustContain(t, "stderr", r.errOut, "meta-deploy.list")
}

// TestHelpIsAnsweredFirst holds that --help or -h anywhere among the arguments prints the usage
// on stdout and exits 0 before the arguments are judged or the queue read; Help is the same text
// for a caller with no queue folder.
func TestHelpIsAnsweredFirst(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--bogus", "--help"}, {"--list", "-h"}} {
		r := newTree(t).exec(&execx.Fake{}, args...)
		if r.code != term.ExitOK || r.errOut != "" || len(r.fake.Calls()) != 0 {
			t.Errorf("%q: exit %d stderr %q ran %v", args, r.code, r.errOut, r.fake.Calls())
		}
		mustContain(t, "stdout", r.out, "meta-deploy: run the queued entries")
	}
	var out bytes.Buffer
	if code := Help(&out); code != term.ExitOK || !strings.HasPrefix(out.String(), "meta-deploy: run the queued entries") {
		t.Errorf("Help: exit %d stdout %q", code, out.String())
	}
}

func TestUnknownArgument(t *testing.T) {
	tr := newTree(t)
	tr.list("00001-demo\n")
	r := tr.exec(&execx.Fake{}, "--bogus")
	if r.code != term.ExitUsage {
		t.Errorf("exit %d", r.code)
	}
	mustContain(t, "stderr", r.errOut, "unknown argument: --bogus")
}

func TestOnlyNeedsAName(t *testing.T) {
	tr := newTree(t)
	tr.list("00001-demo\n")
	r := tr.exec(&execx.Fake{}, "--only")
	if r.code != term.ExitUsage {
		t.Errorf("exit %d", r.code)
	}
	mustContain(t, "stderr", r.errOut, "--only needs an entry name")
}

func TestFailingUnitFailsTheBatchAndIsNamed(t *testing.T) {
	tr := newTree(t)
	acc := tr.script("CLAUDE/Plan/00001-demo/acceptance.bash")
	tr.list("00001-demo/acceptance.bash\n")
	fake := &execx.Fake{}
	fake.On([]string{acc}, execx.Result{ExitCode: 3})
	r := tr.exec(fake)
	if r.code != term.ExitFailure {
		t.Errorf("exit %d", r.code)
	}
	mustContain(t, "stdout", r.out, "FAIL  00001-demo-acceptance.bash (exit 3)", "\n0 of 1 unit passed; 1 failed.\n")
}

func TestExitTwoIsCouldNotEstablishOnlyForAcceptance(t *testing.T) {
	tr := newTree(t)
	acc := tr.script("CLAUDE/Plan/00001-demo/acceptance.bash")
	stage := tr.script("CLAUDE/Plan/00001-demo/deploy-stage-2.bash")
	play := tr.script("playbooks/demo.yml")
	fake := &execx.Fake{}
	for _, p := range []string{acc, stage, play} {
		fake.On([]string{p}, execx.Result{ExitCode: 2})
	}
	tr.list("00001-demo/acceptance.bash\n00001-demo/deploy-stage-2.bash\nplaybooks/demo.yml\n")
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out,
		"UNSET 00001-demo-acceptance.bash (exit 2 — COULD NOT ESTABLISH",
		"FAIL  00001-demo-deploy-stage-2.bash (exit 2)",
		"FAIL  demo.yml (exit 2)",
		"\n0 of 3 units passed; 2 failed, 1 could not establish.\n")
	if r.code != term.ExitFailure {
		t.Errorf("exit %d", r.code)
	}
}

func TestPlanFolderBracketsTheDeployWithTriage(t *testing.T) {
	tr := newTree(t)
	tri := tr.script("CLAUDE/Plan/00005-noisy/triage.bash")
	dep := tr.script("CLAUDE/Plan/00005-noisy/deploy.bash")
	tr.list("00005-noisy --words\n")
	fake := &execx.Fake{}
	fake.On([]string{tri}, execx.Result{ExitCode: 1})
	fake.On([]string{dep}, execx.Result{Stdout: []byte("deploying\n")})
	r := tr.exec(fake)
	if r.code != term.ExitOK {
		t.Errorf("a failed non-gating triage must keep exit 0, got %d", r.code)
	}
	mustContain(t, "stdout", r.out,
		"PASS  00005-noisy/deploy.bash",
		"FAIL  00005-noisy/triage.bash (before) (exit 1, non-gating",
		"\n1 of 3 units passed; 2 non-gating triage runs failed.\n")
	if strings.Contains(r.out, "all 3 units passed.") {
		t.Error("the closing line claims all passed over a failed triage")
	}
	var lines []string
	for _, c := range fake.Calls() {
		lines = append(lines, c.Line())
	}
	want := []string{tri + " --words", dep, tri + " --words"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v, want %v", lines, want)
	}
	log, err := readRegular(filepath.Join(r.captureDir(), "00005-noisy-deploy.log"))
	if err != nil || string(log) != "deploying\n" {
		t.Errorf("deploy log = %q, %v", log, err)
	}
}

// Each script is looked at just before its step, so a triage that makes the deploy script (a plan
// that generates its own scripts) still has it run.
func TestAScriptTheTriageMakesIsStillRun(t *testing.T) {
	tr := newTree(t)
	tri := tr.script("CLAUDE/Plan/00005-gen/triage.bash")
	dep := filepath.Join(filepath.Dir(tri), "deploy.bash")
	tr.list("00005-gen\n")
	fake := &execx.Fake{}
	fake.OnFunc([]string{tri}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, os.WriteFile(dep, []byte("#!/usr/bin/env bash\n"), 0o755)
	})
	r := tr.exec(fake)
	if !fake.Called(dep) {
		t.Fatalf("the deploy the triage made was not run:\n%s", r.out)
	}
}

func TestAcceptanceIsSkippedWhenDeployFailed(t *testing.T) {
	tr := newTree(t)
	dep := tr.script("CLAUDE/Plan/00001-demo/deploy.bash")
	acc := tr.script("CLAUDE/Plan/00001-demo/acceptance.bash")
	tr.list("00001-demo\n")
	fake := &execx.Fake{}
	fake.On([]string{dep}, execx.Result{ExitCode: 5})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out, "FAIL  00001-demo/deploy.bash (exit 5)", "SKIP  00001-demo/acceptance.bash",
		"\n0 of 2 units passed; 1 failed, 1 skipped.\n")
	if r.code != term.ExitFailure || fake.Called(acc) {
		t.Errorf("exit %d, acceptance ran: %v", r.code, fake.Called(acc))
	}
}

// Each outcome is counted on its own and only those that occurred are named (issue #532).
func TestClosingLineCountsEachOutcome(t *testing.T) {
	tr := newTree(t)
	tri := tr.script("CLAUDE/Plan/00001-demo/triage.bash")
	dep := tr.script("CLAUDE/Plan/00001-demo/deploy.bash")
	tr.script("CLAUDE/Plan/00001-demo/acceptance.bash")
	other := tr.script("CLAUDE/Plan/00002-other/acceptance.bash")
	tr.list("00001-demo\n00002-other/acceptance.bash\n")
	fake := &execx.Fake{}
	fake.On([]string{tri}, execx.Result{ExitCode: 1})
	fake.On([]string{dep}, execx.Result{ExitCode: 1})
	fake.On([]string{other}, execx.Result{ExitCode: 2})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out,
		"\n0 of 4 units passed; 1 failed, 1 skipped, 1 could not establish, 1 non-gating triage run failed.\n")
	if r.code != term.ExitFailure {
		t.Errorf("exit %d", r.code)
	}
}

func TestClosingLineUsesTheSingularForOne(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out, "\nall 1 unit passed.\n")
}

func TestPlaybookWordsAndUnitEnvironment(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml --tags sometag\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out, "PASS  demo.yml --tags sometag")
	calls := fake.Calls()
	if len(calls) != 1 || strings.Join(calls[0].Args, " ") != "--tags sometag" {
		t.Fatalf("calls = %v", calls)
	}
	env := strings.Join(calls[0].Env, "\n")
	mustContain(t, "unit environment", env, "PLAN_ASSUME_YES=1", "RUN_BASH_OFFER_ISSUE=0", "RUN_BASH_HEADLESS=0",
		"META_DEPLOY_OWNER_STEPS="+filepath.Join(r.captureDir(), "owner-steps"))
	// The wrapper's own build settings (-mod=vendor, the local toolchain) are for building this
	// command: a unit that builds a Go tool of the nested qa module, which has no vendor/, fails
	// with them. They never reach a unit.
	unset := strings.Join(calls[0].Unset, " ")
	mustContain(t, "unit's unset variables", unset, "GOFLAGS", "GOTOOLCHAIN", "META_DEPLOY_PLAN_ROOT")
	if calls[0].Stdin != nil {
		t.Error("a unit's stdin must be /dev/null (a nil Stdin), not meta-deploy's")
	}
}

const throwaway = "throwaway-fake-sudo-value"

// Issue #707: on a host whose sudo needs a password, a batch of two playbook entries asks once,
// and each play is handed the value on its own stdin pipe as run.bash's unattended single play
// takes it (RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/0), never in argv or the environment.
func TestPasswordHostAsksOnceForTwoPlaybooks(t *testing.T) {
	tr := newTree(t)
	one := tr.script("playbooks/one.yml")
	two := tr.script("playbooks/two.yml")
	tr.list("playbooks/one.yml\nplaybooks/two.yml\n")
	fake := &execx.Fake{}
	fake.On([]string{one}, execx.Result{})
	fake.On([]string{two}, execx.Result{})
	asker := &fakeAsker{needs: true, value: throwaway}
	r := tr.execAsking(fake, asker)
	if r.code != term.ExitOK || asker.asks != 1 {
		t.Fatalf("exit %d, asked %d times\n%s%s", r.code, asker.asks, r.out, r.errOut)
	}
	calls := fake.Calls()
	if len(calls) != 2 {
		t.Fatalf("calls = %v", calls)
	}
	for _, c := range calls {
		if c.Feed == nil || !c.Feed.Secret.Is(throwaway) || c.Stdin != nil {
			t.Errorf("%s: the value is not its stdin feed (feed %v, stdin %v)", c.Name, c.Feed, c.Stdin)
		}
		env := strings.Join(c.Env, "\n")
		mustContain(t, "playbook environment", env, "RUN_BASH_HEADLESS=1", "RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/0")
		if strings.Contains(env, "RUN_BASH_HEADLESS=0") {
			t.Errorf("%s: both headless settings given:\n%s", c.Name, env)
		}
	}
}

// A host whose sudo needs no password is asked nothing, and its plays run as before.
func TestNoPasswordHostAsksNothing(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	asker := &fakeAsker{}
	r := tr.execAsking(fake, asker)
	calls := fake.Calls()
	if r.code != term.ExitOK || asker.asks != 0 || len(calls) != 1 || calls[0].Feed != nil {
		t.Fatalf("exit %d, asked %d, calls %v", r.code, asker.asks, calls)
	}
}

// The value is nowhere a process or a later reader could find it: not in any argv or
// environment of a command run, not on the terminal, not in any capture log or summary.
func TestPasswordIsWrittenNowhere(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	dep := tr.script("CLAUDE/Plan/00007-x/deploy.bash")
	tr.list("playbooks/demo.yml\n00007-x\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{Stdout: []byte("ran\n")})
	fake.On([]string{"sudo"}, execx.Result{})
	fake.On([]string{dep}, execx.Result{Stdout: []byte("deployed\n")})
	r := tr.execAsking(fake, &fakeAsker{needs: true, value: throwaway})
	if r.code != term.ExitOK {
		t.Fatalf("exit %d\n%s%s", r.code, r.out, r.errOut)
	}
	if strings.Contains(r.out+r.errOut, throwaway) {
		t.Error("the value reached the terminal")
	}
	for _, c := range fake.Calls() {
		if strings.Contains(strings.Join(append(append([]string{}, c.Args...), c.Env...), "\n"), throwaway) {
			t.Errorf("%s: the value is in its argv or environment", c.Name)
		}
	}
	walkErr := filepath.WalkDir(tr.root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := readRegular(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(throwaway)) {
			t.Errorf("the value is written in %s", path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
}

// A real playbook unit reads the value exactly, once, from the path it is handed
// (RUN_BASH_SUDO_PASSWORD_FILE, the anonymous pipe on its stdin), as run.bash reads an inherited
// descriptor; the child prints only a digest of what it read, and nothing else holds the value.
func TestARealUnitReadsTheValueFromItsStdinPipe(t *testing.T) {
	tr := newTree(t)
	tr.file("playbooks/demo.yml", "#!/usr/bin/env bash\nset -euo pipefail\n"+
		"[[ \"${RUN_BASH_SUDO_PASSWORD_FILE}\" == /dev/fd/0 ]]\n"+
		"read_once=\"$(cat \"${RUN_BASH_SUDO_PASSWORD_FILE}\")\"\n"+
		"printf 'digest %s\\n' \"$(printf '%s' \"${read_once}\" | sha256sum | cut -d' ' -f1)\"\n", 0o755)
	tr.list("playbooks/demo.yml\n")
	var out, errOut bytes.Buffer
	env := Env{
		Runner: execx.OS{}, Stdout: &out, Stderr: &errOut, PlanRoot: tr.planRoot,
		Sudo: &fakeAsker{needs: true, value: throwaway},
		Now:  func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) },
	}
	code := App{Env: env}.Run(context.Background(), nil)
	if code != term.ExitOK {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errOut.String())
	}
	want := fmt.Sprintf("digest %x\n", sha256.Sum256([]byte(throwaway)))
	mustContain(t, "the unit's output", out.String(), want)
	if strings.Contains(out.String()+errOut.String(), throwaway) {
		t.Error("the value reached the terminal")
	}
}

// A password that could not be had stops the batch before any unit runs.
func TestNoPasswordRunsNothing(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	fake := &execx.Fake{}
	r := tr.execAsking(fake, &fakeAsker{needs: true, err: fmt.Errorf("no terminal to ask the sudo password on")})
	if r.code != term.ExitFailure || len(fake.Calls()) != 0 {
		t.Fatalf("exit %d, calls %v", r.code, fake.Calls())
	}
	mustContain(t, "stderr", r.errOut, "no terminal to ask the sudo password on", "Nothing ran")
}

// A plan script keeps its own plan_prime_sudo; meta-deploy keeps sudo's cached credential fresh
// before each one from the value it holds (fed, never argv), so that priming asks nothing even
// late in a long batch.
func TestPlanScriptFindsSudoFresh(t *testing.T) {
	tr := newTree(t)
	dep := tr.script("CLAUDE/Plan/00007-x/deploy.bash")
	tr.list("00007-x\n")
	fake := &execx.Fake{}
	fake.On([]string{"sudo"}, execx.Result{})
	fake.On([]string{dep}, execx.Result{})
	r := tr.execAsking(fake, &fakeAsker{needs: true, value: throwaway})
	calls := fake.Calls()
	if r.code != term.ExitOK || len(calls) != 2 {
		t.Fatalf("exit %d, calls %v", r.code, calls)
	}
	if calls[0].Line() != "sudo -S -p  -v" || calls[0].Feed == nil || !calls[0].Feed.Secret.Is(throwaway) || calls[1].Name != dep {
		t.Errorf("calls = %q then %q (feed %v)", calls[0].Line(), calls[1].Line(), calls[0].Feed)
	}
	if calls[1].Feed != nil {
		t.Error("a plan script was handed the value")
	}
}

// A credential sudo would not refresh fails that unit, named, and runs it not.
func TestPlanScriptNotRunWhenSudoRefuses(t *testing.T) {
	tr := newTree(t)
	dep := tr.script("CLAUDE/Plan/00007-x/deploy.bash")
	tr.list("00007-x\n")
	fake := &execx.Fake{}
	fake.On([]string{"sudo"}, execx.Result{ExitCode: 1})
	r := tr.execAsking(fake, &fakeAsker{needs: true, value: throwaway})
	if r.code != term.ExitFailure || fake.Called(dep) {
		t.Fatalf("exit %d, deploy ran %v", r.code, fake.Called(dep))
	}
	mustContain(t, "unit log and stdout", r.out, "FAIL  00007-x/deploy.bash (not run: sudo would not take the run's password")
}

// changed-plays has no unattended route that keeps the value out of a file (run.bash's batch
// path writes one), so until the owner rules it stays as it was and says plainly that a
// password host is asked once per changed play. It alone asks nothing at the start.
func TestChangedPlaysOnAPasswordHostSaysItAsksPerPlay(t *testing.T) {
	tr := newTree(t)
	runBash := tr.script("run.bash")
	tr.list("changed-plays\n")
	fake := &execx.Fake{}
	fake.On([]string{runBash}, execx.Result{})
	asker := &fakeAsker{needs: true, value: throwaway}
	r := tr.execAsking(fake, asker)
	calls := fake.Calls()
	if r.code != term.ExitOK || asker.asks != 0 || len(calls) != 1 || calls[0].Feed != nil {
		t.Fatalf("exit %d, asked %d, calls %v", r.code, asker.asks, calls)
	}
	mustContain(t, "stdout", r.out, "asks for the sudo password once per changed play")
}

// --list runs nothing, so it asks nothing.
func TestListAsksNothing(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	asker := &fakeAsker{needs: true, value: throwaway}
	tr.execAsking(&execx.Fake{}, asker, "--list")
	if asker.probes != 0 || asker.asks != 0 {
		t.Errorf("--list probed %d and asked %d times", asker.probes, asker.asks)
	}
}

// hostVars writes the checkout's host_vars file, the one a when-hostvar= guard reads.
func (tr tree) hostVars(body string) {
	tr.t.Helper()
	tr.file(hostVarsFile, body, 0o600)
}

// M10: a guarded entry whose key this host's host_vars does not hold is not run, is reported as not
// on this host, and is counted apart from failures, so the batch can still pass.
func TestGuardedEntryNotOnThisHostIsSkippedNotFailed(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.hostVars("other_key: 1\n")
	tr.list("playbooks/demo.yml --tags a when-hostvar=teamchat_element_teams\nplaybooks/demo.yml --tags b\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out,
		"===> demo.yml --tags a SKIPPED — not on this host",
		"SKIP  demo.yml --tags a (not on this host: its host_vars has no teamchat_element_teams)",
		"PASS  demo.yml --tags b",
		"\n1 of 2 units passed; 1 not on this host.\n")
	if r.code != term.ExitOK {
		t.Errorf("exit %d, want 0: an entry not on this host is not a failure\n%s", r.code, r.errOut)
	}
	calls := fake.Calls()
	if len(calls) != 1 || strings.Join(calls[0].Args, " ") != "--tags b" {
		t.Fatalf("calls = %v, want only the unguarded entry", calls)
	}
}

// Every kind of entry obeys its guard: a plan folder, a plan script and changed-plays not on this
// host are not run, each is reported, and none fails the batch.
func TestGuardedEntriesOfEveryKindAreNotRunHere(t *testing.T) {
	tr := newTree(t)
	tr.script("CLAUDE/Plan/00002-other/deploy-stage.bash")
	tr.script("run.bash")
	tr.hostVars("other_key: 1\n")
	tr.list("00001-demo when-hostvar=k\n00002-other/deploy-stage.bash when-hostvar=k\nchanged-plays when-hostvar=k\n")
	fake := &execx.Fake{}
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out,
		"SKIP  00001-demo (not on this host: its host_vars has no k)",
		"SKIP  00002-other-deploy-stage.bash (not on this host: its host_vars has no k)",
		"SKIP  run.bash --changed --yes (not on this host: its host_vars has no k)",
		"\n0 of 3 units passed; 3 not on this host.\n")
	if len(fake.Calls()) != 0 || r.code != term.ExitOK {
		t.Fatalf("exit %d, calls %v: no guarded entry may run here", r.code, fake.Calls())
	}
}

// An entry not on this host never hides a failure: the batch with both still exits 1.
func TestASkipDoesNotHideAFailure(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.hostVars("other_key: 1\n")
	tr.list("playbooks/demo.yml --tags a when-hostvar=k\nplaybooks/demo.yml --tags b\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{ExitCode: 3})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out, "FAIL  demo.yml --tags b (exit 3)", "\n0 of 2 units passed; 1 failed, 1 not on this host.\n")
	if r.code != term.ExitFailure {
		t.Fatalf("exit %d, want 1: a skipped entry must not turn a failed batch green", r.code)
	}
}

// A guarded entry whose key is present runs, and the guard word is not passed to it.
func TestGuardedEntryRunsWhenTheKeyIsPresent(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.hostVars("teamchat_element_teams:\n  - team: a\n")
	tr.list("playbooks/demo.yml --tags a when-hostvar=teamchat_element_teams\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out, "PASS  demo.yml --tags a\n", "\nall 1 unit passed.\n")
	calls := fake.Calls()
	if len(calls) != 1 || strings.Join(calls[0].Args, " ") != "--tags a" {
		t.Fatalf("calls = %v, want the guard word kept off the unit's argv", calls)
	}
}

// A present key with an empty or null value still runs: the play's own assert judges the value.
func TestGuardedEntryRunsForAPresentEmptyKey(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.hostVars("teamchat_element_teams:\n")
	tr.list("playbooks/demo.yml when-hostvar=teamchat_element_teams\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake)
	if len(fake.Calls()) != 1 || r.code != term.ExitOK {
		t.Fatalf("calls = %v, exit %d", fake.Calls(), r.code)
	}
}

// A host_vars file that cannot be read or parsed is refused before anything runs, never read as
// "not on this host".
func TestUnreadableHostVarsIsRefusedBeforeAnythingRuns(t *testing.T) {
	for _, c := range []struct {
		name, body string
		write, dir bool
		wantErr    string
	}{
		{name: "missing", wantErr: "cannot read the host_vars"},
		// A named pipe would block the read for ever; anything not a regular file is refused
		// before it is opened.
		{name: "a directory, not a regular file", dir: true, wantErr: "it is not a regular file"},
		{name: "not YAML", body: "a: [\n", write: true, wantErr: "cannot read the host_vars"},
		{name: "a key given twice", body: "k: 1\nk: 2\n", write: true, wantErr: "cannot read the host_vars"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t)
			play := tr.script("playbooks/demo.yml")
			if c.write {
				tr.hostVars(c.body)
			}
			if c.dir {
				if err := os.MkdirAll(filepath.Join(tr.root, hostVarsFile), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			tr.list("playbooks/demo.yml --tags b\nplaybooks/demo.yml when-hostvar=k\n")
			fake := &execx.Fake{}
			fake.On([]string{play}, execx.Result{})
			r := tr.exec(fake)
			mustContain(t, "stderr", r.errOut, "[FATAL] ", c.wantErr, "when-hostvar=k")
			if r.code != term.ExitFailure || len(fake.Calls()) != 0 {
				t.Fatalf("exit %d, calls %v: want 1 and nothing run", r.code, fake.Calls())
			}
		})
	}
}

// With no guarded entry selected the host_vars file is never read, so a checkout without one runs.
func TestNoGuardSelectedNeedsNoHostVars(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml --tags b\nplaybooks/demo.yml when-hostvar=k\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake, "--only", "playbooks/demo.yml --tags b")
	if r.code != term.ExitOK || len(fake.Calls()) != 1 {
		t.Fatalf("exit %d, calls %v\n%s", r.code, fake.Calls(), r.errOut)
	}
}

// --list shows each entry's guard and whether this host runs it, and still runs nothing.
func TestListShowsTheGuard(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/demo.yml")
	tr.hostVars("present_key: 1\n")
	tr.list("playbooks/demo.yml when-hostvar=present_key\nplaybooks/demo.yml --tags a when-hostvar=absent_key\n")
	fake := &execx.Fake{}
	r := tr.exec(fake, "--list")
	mustContain(t, "stdout", r.out,
		"demo.yml   (when-hostvar=present_key: runs here)",
		"demo.yml --tags a  (when-hostvar=absent_key: not on this host)",
		"(--only 'playbooks/demo.yml when-hostvar=present_key')")
	if len(fake.Calls()) != 0 || r.code != term.ExitOK {
		t.Fatalf("exit %d, calls %v", r.code, fake.Calls())
	}
}

// --list runs nothing, so a checkout with no readable host_vars (the CCY container's, CI's) still
// has its list validated: each guard is marked as not judged here, and the reason a run would
// refuse is said on stderr, never hidden.
func TestListWithoutHostVarsStillValidatesTheList(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml when-hostvar=k\nplaybooks/demo.yml --tags a when-hostvar=k\n")
	fake := &execx.Fake{}
	r := tr.exec(fake, "--list")
	mustContain(t, "stdout", r.out, "(when-hostvar=k: cannot tell here)", "--list changed nothing.")
	mustContain(t, "stderr", r.errOut, "[NOTE] ", "cannot read the host_vars", "a run would refuse")
	if r.code != term.ExitOK || len(fake.Calls()) != 0 {
		t.Fatalf("exit %d, calls %v", r.code, fake.Calls())
	}
	if strings.Count(r.errOut, "when-hostvar=k") != 1 {
		t.Errorf("a guard key two entries share is named once:\n%s", r.errOut)
	}
}

func TestChangedPlaysRunsRunBashAtItsPlaceInTheList(t *testing.T) {
	tr := newTree(t)
	first := tr.script("CLAUDE/Plan/00004-order/first.bash")
	second := tr.script("CLAUDE/Plan/00004-order/second.bash")
	runBash := tr.script("run.bash")
	tr.list("00004-order/first.bash\nchanged-plays\n00004-order/second.bash\n")
	fake := &execx.Fake{}
	for _, p := range []string{first, second, runBash} {
		fake.On([]string{p}, execx.Result{})
	}
	r := tr.exec(fake)
	var lines []string
	for _, c := range fake.Calls() {
		lines = append(lines, c.Line())
	}
	want := []string{first, runBash + " --changed --yes", second}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("calls = %v, want %v", lines, want)
	}
	mustContain(t, "stdout", r.out, "PASS  run.bash --changed --yes", "00004-order-first.bash")
}

// A second changed-plays (named for why it runs there) is a unit of its own: its summary row
// names it, and it never writes over the first one's log.
func TestSuffixedChangedPlaysKeepsItsOwnLogAndLabel(t *testing.T) {
	tr := newTree(t)
	runBash := tr.script("run.bash")
	tr.list("changed-plays\nchanged-plays-after-pin\n")
	fake := &execx.Fake{}
	fake.On([]string{runBash}, execx.Result{})
	r := tr.exec(fake)
	mustContain(t, "stdout", r.out, "PASS  run.bash --changed --yes", "PASS  changed-plays-after-pin")
	for _, log := range []string{"run.bash.log", "changed-plays-after-pin.log"} {
		if _, err := readRegular(filepath.Join(r.captureDir(), log)); err != nil {
			t.Errorf("log %s: %v", log, err)
		}
	}
}

// One playbook listed twice with different arguments is two units: the second log does not
// replace the first.
func TestRepeatedPlaybookKeepsEachLog(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml --tags one\nplaybooks/demo.yml --tags two\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake)
	for _, log := range []string{"demo.yml.log", "demo.yml-2.log"} {
		if _, err := readRegular(filepath.Join(r.captureDir(), log)); err != nil {
			t.Errorf("log %s: %v", log, err)
		}
	}
}

func TestOwnerStepsPrintAfterTheSummaryInFileNameOrder(t *testing.T) {
	tr := newTree(t)
	a := tr.script("CLAUDE/Plan/00007-steps/deploy.bash")
	b := tr.script("CLAUDE/Plan/00008-steps/deploy.bash")
	tr.list("00007-steps\n00008-steps\n")
	write := func(name, text string) func(execx.Cmd) (execx.Result, error) {
		return func(c execx.Cmd) (execx.Result, error) {
			dir := ""
			for _, kv := range c.Env {
				if v, ok := strings.CutPrefix(kv, "META_DEPLOY_OWNER_STEPS="); ok {
					dir = v
				}
			}
			return execx.Result{}, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
		}
	}
	fake := &execx.Fake{}
	fake.OnFunc([]string{a}, write("00007.txt", "OWNER STEP: sign in\n"))
	fake.OnFunc([]string{b}, write("00002.txt", "OWNER STEP: first\n"))
	r := tr.exec(fake)
	_, after, ok := strings.Cut(r.out, "Summary")
	if !ok || !strings.Contains(after, "OWNER STEP: first\nOWNER STEP: sign in") {
		t.Errorf("owner steps are not after the summary in file-name order:\n%s", r.out)
	}
	sum, err := readRegular(filepath.Join(r.captureDir(), "summary.txt"))
	if err != nil || !strings.Contains(string(sum), "OWNER STEP: sign in") {
		t.Errorf("summary.txt = %q, %v", sum, err)
	}
}

func TestOnlyRunsJustTheNamedEntriesAndRefusesUnknownOnes(t *testing.T) {
	tr := newTree(t)
	a := tr.script("CLAUDE/Plan/00007-steps/deploy.bash")
	b := tr.script("CLAUDE/Plan/00008-steps/deploy.bash")
	c := tr.script("CLAUDE/Plan/00009-steps/deploy.bash")
	tr.list("00007-steps\n00008-steps\n00009-steps\n")
	fake := &execx.Fake{}
	for _, p := range []string{a, b, c} {
		fake.On([]string{p}, execx.Result{})
	}
	r := tr.exec(fake, "--only", "00009-steps", "--only=00007-steps")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.errOut)
	}
	var lines []string
	for _, call := range fake.Calls() {
		lines = append(lines, call.Line())
	}
	if strings.Join(lines, "|") != a+"|"+c {
		t.Errorf("ran %v, want only the named two in list order", lines)
	}
	mustContain(t, "stdout", r.out, "2 entries:", "all 2 units passed.")

	fake = &execx.Fake{}
	r = tr.exec(fake, "--only", "00099-gone")
	if r.code != term.ExitUsage || len(fake.Calls()) != 0 {
		t.Errorf("exit %d, calls %v", r.code, fake.Calls())
	}
	mustContain(t, "stderr", r.errOut, "00099-gone", "00007-steps", "00008-steps", "00009-steps")

	fake = &execx.Fake{}
	r = tr.exec(fake, "--list", "--only", "00008-steps")
	mustContain(t, "stdout", r.out, "1 entry:", "--list changed nothing")
}

// A unit that exited 0 but left a process holding its output has passed (M7): os/exec returns
// exec.ErrWaitDelay only for a command that otherwise succeeded, so the 0 is the unit's own
// status, and a deploy that reopens a desktop application (which inherits the unit's output)
// is a good deploy whose acceptance must run.
func TestUnitWithAProcessStillHoldingItsOutputHasPassed(t *testing.T) {
	tr := newTree(t)
	dep := tr.script("CLAUDE/Plan/00001-demo/deploy.bash")
	acc := tr.script("CLAUDE/Plan/00001-demo/acceptance.bash")
	tr.list("00001-demo\n")
	fake := &execx.Fake{}
	fake.OnError([]string{dep}, fmt.Errorf("run deploy: a process it started still held its output: %w", exec.ErrWaitDelay))
	fake.On([]string{acc}, execx.Result{})
	r := tr.exec(fake)
	if r.code != term.ExitOK {
		t.Errorf("exit %d\n%s", r.code, r.out)
	}
	mustContain(t, "stdout", r.out, "PASS  00001-demo/deploy.bash", "PASS  00001-demo/acceptance.bash")
}

// The leftover is not dropped beside the pass: the summary's row says the unit left a process
// holding its output.
func TestUnitThatLeftAProcessHoldingItsOutputSaysSoInTheSummary(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	fake := &execx.Fake{}
	fake.OnError([]string{play}, fmt.Errorf("run demo: %w", exec.ErrWaitDelay))
	r := tr.exec(fake)
	if r.code != term.ExitOK {
		t.Errorf("exit %d\n%s", r.code, r.out)
	}
	mustContain(t, "stdout", r.out, "PASS  demo.yml (left a process holding its output)")
	sum, err := readRegular(filepath.Join(r.captureDir(), "summary.txt"))
	if err != nil || !strings.Contains(string(sum), "PASS  demo.yml (left a process holding its output)") {
		t.Errorf("summary.txt = %q, %v", sum, err)
	}
}

// The unit's own log says it too, so a reader of the log alone sees why its output may have
// been cut short.
func TestUnitThatLeftAProcessHoldingItsOutputSaysSoInItsLog(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	fake := &execx.Fake{}
	fake.OnError([]string{play}, fmt.Errorf("run demo: %w", exec.ErrWaitDelay))
	r := tr.exec(fake)
	log, err := readRegular(filepath.Join(r.captureDir(), "demo.yml.log"))
	if err != nil || !strings.Contains(string(log), "meta-deploy: demo.yml left a process holding its output") {
		t.Errorf("demo.yml.log = %q, %v", log, err)
	}
}

// A unit that could not start is failed with the reason, not given an exit status of 127 it
// never had.
func TestUnitThatCouldNotStartFailsWithTheReason(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml\n")
	fake := &execx.Fake{}
	fake.OnError([]string{play}, errors.New("run demo: no such file"))
	r := tr.exec(fake)
	if r.code != term.ExitFailure {
		t.Errorf("exit %d\n%s", r.code, r.out)
	}
	mustContain(t, "stdout", r.out, "FAIL  demo.yml (could not start: run demo: no such file)")
}

func TestListShowsTheNameOnlyTakes(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml --tags sometag\n")
	r := tr.exec(&execx.Fake{}, "--list")
	mustContain(t, "stdout", r.out, "demo.yml --tags sometag", "(--only 'playbooks/demo.yml --tags sometag')")
}

// The line the incident needed: a whole entry line, quoted, through the command, runs that one
// entry with its own arguments and not the other entry sharing its path.
func TestOnlyTakesAWholeLineThroughTheCommand(t *testing.T) {
	tr := newTree(t)
	play := tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml --tags one\nplaybooks/demo.yml   --tags two\n")
	fake := &execx.Fake{}
	fake.On([]string{play}, execx.Result{})
	r := tr.exec(fake, "--only", "playbooks/demo.yml --tags two")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.errOut)
	}
	calls := fake.Calls()
	if len(calls) != 1 || strings.Join(calls[0].Args, " ") != "--tags two" {
		t.Fatalf("calls = %v; want the one entry tagged two", calls)
	}
}

// The same line typed without quotes reaches the command as several arguments; the refusal says
// to quote it.
func TestUnquotedOnlyLineIsExplained(t *testing.T) {
	tr := newTree(t)
	tr.script("playbooks/demo.yml")
	tr.list("playbooks/demo.yml --tags two\n")
	fake := &execx.Fake{}
	r := tr.exec(fake, "--only", "playbooks/demo.yml", "--tags", "two")
	if r.code != term.ExitUsage || len(fake.Calls()) != 0 {
		t.Fatalf("exit %d, calls %v", r.code, fake.Calls())
	}
	mustContain(t, "stderr", r.errOut, "unknown argument: --tags", "in quotes after --only")
}

func TestUnitThatCannotStartFailsTheBatch(t *testing.T) {
	tr := newTree(t)
	p := tr.script("CLAUDE/Plan/00001-demo/deploy-stage-2.bash")
	tr.list("00001-demo/deploy-stage-2.bash\n")
	fake := &execx.Fake{}
	fake.OnError([]string{p}, &execx.NotInstalledError{Name: p})
	r := tr.exec(fake)
	if r.code != term.ExitFailure {
		t.Errorf("exit %d", r.code)
	}
	mustContain(t, "stdout", r.out, "FAIL  00001-demo-deploy-stage-2.bash")
}
