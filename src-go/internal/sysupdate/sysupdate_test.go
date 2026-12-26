package sysupdate

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bootfloor"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// world is a fake machine: every program answers success unless a test says otherwise, and
// the recorded calls say what a run did, in order.
type world struct {
	fake   *execx.Fake
	out    bytes.Buffer
	errOut bytes.Buffer
	// flatErr is how the lookup of flatpak on PATH fails; nil finds it.
	flatErr error
	// boot is what /boot holds and bootFree its free space; bootErr is a /boot that cannot
	// be listed. The default is one 100 MiB kernel set with 500 MiB free, above its floor.
	boot     []bootfloor.File
	bootFree uint64
	bootErr  error
}

const mib = uint64(1) << 20

func newWorld() *world {
	w := &world{fake: &execx.Fake{}, bootFree: 500 * mib, boot: []bootfloor.File{
		{Name: "vmlinuz-" + newestKernel, Size: 20 * mib},
		{Name: "initramfs-" + newestKernel + ".img", Size: 80 * mib},
	}}
	for _, p := range [][]string{{"fwupdmgr"}, {"dnf"}, {"flatpak"}, {"sudo"}, {"logger"}} {
		w.fake.On(p, execx.Result{})
	}
	// Nothing is building: pgrep finds no akmods and the unit is inactive.
	w.fake.On([]string{"pgrep"}, execx.Result{ExitCode: 1})
	w.fake.On([]string{"systemctl", "is-active", "akmods"}, execx.Result{ExitCode: 3, Stdout: []byte("inactive\n")})
	return w
}

const newestKernel = "6.18.4-200.fc44.x86_64"

// onKernel says which kernel is running; the newest installed one is always newestKernel.
func (w *world) onKernel(running string) {
	w.fake.On([]string{"uname", "-r"}, execx.Result{Stdout: []byte(running + "\n")})
	w.fake.On([]string{"rpm", "-q", "kernel-core", "--last"}, execx.Result{Stdout: []byte(
		"kernel-core-" + newestKernel + " Mon 08 Dec 2026 02:00:00\nkernel-core-6.17.0-100.fc44.x86_64 Mon 01 Dec 2026 02:00:00\n")})
}

func (w *world) env() Env {
	return Env{
		Runner: w.fake,
		Sudo:   &sudo.Sudo{Runner: w.fake, Term: &term.Term{Err: &w.errOut}, Stdout: &w.out},
		Stdout: &w.out,
		Stderr: &w.errOut,
		LookPath: func(name string) (string, error) {
			if name == "flatpak" && w.flatErr != nil {
				return "", &exec.Error{Name: name, Err: w.flatErr}
			}
			return "/usr/bin/" + name, nil
		},
		Sleep:  func(time.Duration) {},
		Getenv: func(k string) string { return map[string]string{"SUDO_USER": "alice"}[k] },
		BootFiles: func(string) ([]bootfloor.File, error) {
			return w.boot, w.bootErr
		},
		Statfs: func(path string) (Space, error) {
			if path != bootfloor.Dir {
				return Space{}, errors.New("no such filesystem")
			}
			return Space{Total: 974 * mib, Free: w.bootFree}, nil
		},
	}
}

func (w *world) lines() []string {
	var out []string
	for _, c := range w.fake.Calls() {
		out = append(out, c.Line())
	}
	return out
}

func indexOf(lines []string, prefix string) int {
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	return -1
}

func TestStepsRunInTheOrderTheShutdownToolAlwaysUsed(t *testing.T) {
	w := newWorld()
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if len(res.Failed) != 0 {
		t.Fatalf("nothing should have failed: %v", res.Failed)
	}
	want := []string{
		"fwupdmgr refresh --force",
		"fwupdmgr update -y --no-reboot-check",
		"dnf -y upgrade",
		"flatpak update --system -y",
		"flatpak uninstall --system --unused -y",
		"sudo -n -u alice -H flatpak update --user -y",
		"sudo -n -u alice -H flatpak uninstall --user --unused -y",
		"sudo -n -u alice -H bash -lc pipx upgrade-all",
		"sudo -n -u alice -H bash -lc rustup update",
	}
	got := w.lines()
	last := -1
	for _, prefix := range want {
		i := indexOf(got, prefix)
		if i < 0 {
			t.Fatalf("step %q was never run; calls: %v", prefix, got)
		}
		if i < last {
			t.Fatalf("step %q ran out of order; calls: %v", prefix, got)
		}
		last = i
	}
}

func TestFirmwareExitTwoMeansNothingToDoAndIsNotAFailure(t *testing.T) {
	w := newWorld()
	w.fake.On([]string{"fwupdmgr"}, execx.Result{ExitCode: 2})
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if len(res.Failed) != 0 {
		t.Fatalf("exit 2 is 'nothing to do', not a failure: %v", res.Failed)
	}
}

func TestAFailedStepIsNamedJournalledAndTheRunGoesOn(t *testing.T) {
	w := newWorld()
	w.fake.On([]string{"flatpak", "update", "--system"}, execx.Result{ExitCode: 1})
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if len(res.Failed) != 1 || res.Failed[0] != "system Flatpak update" {
		t.Fatalf("failed steps = %v", res.Failed)
	}
	if indexOf(w.lines(), "sudo -n -u alice -H bash -lc rustup update") < 0 {
		t.Fatalf("the run stopped at a failed Flatpak update: %v", w.lines())
	}
	if indexOf(w.lines(), "logger -t shutdown-with-update -p user.err -- system Flatpak update failed") < 0 {
		t.Fatalf("the failure was not journalled: %v", w.lines())
	}
}

func TestADnfFailureIsReportedAndOnlyAStrictRunStops(t *testing.T) {
	loose := newWorld()
	loose.fake.On([]string{"dnf"}, execx.Result{ExitCode: 1})
	res := Run(context.Background(), loose.env(), Options{User: "alice"})
	if !res.DNFFailed || res.Stopped {
		t.Fatalf("a loose run goes on past dnf: %+v", res)
	}
	if indexOf(loose.lines(), "flatpak update --system") < 0 {
		t.Fatalf("a loose run skipped the Flatpak step: %v", loose.lines())
	}

	strict := newWorld()
	strict.fake.On([]string{"dnf"}, execx.Result{ExitCode: 1})
	res = Run(context.Background(), strict.env(), Options{User: "alice", Strict: true})
	if !res.DNFFailed || !res.Stopped {
		t.Fatalf("a strict run stops at a failed dnf: %+v", res)
	}
	if indexOf(strict.lines(), "flatpak update --system") >= 0 {
		t.Fatalf("a strict run went past a failed dnf: %v", strict.lines())
	}
}

func TestWithoutFlatpakThoseStepsAreSkippedAndSaid(t *testing.T) {
	w := newWorld()
	w.flatErr = exec.ErrNotFound
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if len(res.Failed) != 0 {
		t.Fatalf("a missing flatpak is not a failure: %v", res.Failed)
	}
	if indexOf(w.lines(), "flatpak") >= 0 {
		t.Fatalf("flatpak ran though it is not installed: %v", w.lines())
	}
	if !strings.Contains(w.errOut.String(), "flatpak not installed, skipping.") {
		t.Fatalf("the skip was not said: %q", w.errOut.String())
	}
}

func TestAFlatpakLookupThatFailsIsAFailedStepNotAMissingFlatpak(t *testing.T) {
	w := newWorld()
	w.flatErr = fs.ErrPermission
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if len(res.Failed) != 1 || res.Failed[0] != "Flatpak lookup" {
		t.Fatalf("failed steps = %v", res.Failed)
	}
	if said := w.errOut.String(); strings.Contains(said, "not installed") || !strings.Contains(said, fs.ErrPermission.Error()) {
		t.Fatalf("stderr %q", said)
	}
	if indexOf(w.lines(), "flatpak update --system -y") >= 0 {
		t.Fatalf("flatpak ran though it was not found: %v", w.lines())
	}
}

// rustupProbe is the argv of the probe for the user's rustup.
var rustupProbe = []string{"sudo", "-n", "-u", "alice", "-H", "bash", "-lc", "command -v rustup >/dev/null || exit 3"}

func TestAToolTheUserDoesNotHaveIsSkippedNotFailed(t *testing.T) {
	w := newWorld()
	w.fake.On(rustupProbe, execx.Result{ExitCode: 3})
	res := Run(context.Background(), w.env(), Options{User: "alice"})
	if len(res.Failed) != 0 {
		t.Fatalf("an absent rustup is not a failure: %v", res.Failed)
	}
	if indexOf(w.lines(), "sudo -n -u alice -H bash -lc rustup update") >= 0 {
		t.Fatalf("rustup update ran with no rustup: %v", w.lines())
	}
	if !strings.Contains(w.errOut.String(), "rustup not installed for alice, skipping.") {
		t.Fatalf("the skip was not said: %q", w.errOut.String())
	}
}

// Issue #719: the probe runs through sudo and a login shell, and their own failures (sudo's
// exit 1, a shell's 2, 126 or 127) are not "the user has no such tool".
func TestAProbeWhoseCarrierFailsIsAFailureNotASkip(t *testing.T) {
	for _, code := range []int{1, 2, 126, 127} {
		w := newWorld()
		w.fake.On(rustupProbe, execx.Result{ExitCode: code, Stderr: []byte("sudo: unknown user alice\n")})
		res := Run(context.Background(), w.env(), Options{User: "alice"})
		if indexOf(res.Failed, "rustup update") < 0 {
			t.Errorf("exit %d: a probe that could not answer must fail the step, got failed %v", code, res.Failed)
		}
		if strings.Contains(w.errOut.String(), "rustup not installed") {
			t.Errorf("exit %d: a failed probe was said as an absent tool: %q", code, w.errOut.String())
		}
	}
}

// pgrep exits 1 for no match, and 2 or 3 when it could not look: those are not "nothing is
// building".
func TestAPgrepThatCannotLookIsAFailureOfTheWait(t *testing.T) {
	for _, code := range []int{2, 3} {
		w := newWorld()
		w.fake.On([]string{"pgrep"}, execx.Result{ExitCode: code, Stderr: []byte("pgrep: cannot read /proc\n")})
		res := Run(context.Background(), w.env(), Options{User: "alice"})
		if indexOf(res.Failed, "kernel module build check") < 0 {
			t.Errorf("pgrep exit %d must fail the build check, got failed %v", code, res.Failed)
		}
	}
}

func TestTheRunWaitsForAkmodsAndGivesUpAfterSixtyPolls(t *testing.T) {
	w := newWorld()
	w.fake.On([]string{"pgrep"}, execx.Result{})
	slept := 0
	env := w.env()
	env.Sleep = func(time.Duration) { slept++ }
	Run(context.Background(), env, Options{User: "alice"})
	if slept != 60 {
		t.Fatalf("polled %d times, want 60 (five minutes at five seconds)", slept)
	}
	if !strings.Contains(w.errOut.String(), "akmods took longer than 5 minutes") {
		t.Fatalf("the give-up was not said: %q", w.errOut.String())
	}
}

func TestVerdictNamesANewKernel(t *testing.T) {
	w := newWorld()
	w.onKernel("6.17.0-100.fc44.x86_64")
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{})
	needed, reason, err := Verdict(context.Background(), w.env())
	if err != nil || !needed || !strings.Contains(reason, "6.18.4-200.fc44.x86_64") || !strings.Contains(reason, "6.17.0-100.fc44.x86_64") {
		t.Fatalf("verdict = %v %q %v", needed, reason, err)
	}
}

func TestVerdictFollowsDnfNeedsRestarting(t *testing.T) {
	w := newWorld()
	w.onKernel(newestKernel)
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{ExitCode: 1, Stdout: []byte(
		"Core libraries or services have been updated since boot-up:\n  * glibc\n\nReboot is required to fully utilize these updates.\n")})
	needed, reason, err := Verdict(context.Background(), w.env())
	if err != nil || !needed || !strings.Contains(reason, "Core libraries or services have been updated") {
		t.Fatalf("verdict = %v %q %v", needed, reason, err)
	}
}

func TestVerdictSaysNoWhenNothingIsPending(t *testing.T) {
	w := newWorld()
	w.onKernel(newestKernel)
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{})
	needed, reason, err := Verdict(context.Background(), w.env())
	if err != nil || needed {
		t.Fatalf("no reboot is pending: %v %q %v", needed, reason, err)
	}
}

func TestAVerdictThatCannotBeReadIsAnErrorNotAGuess(t *testing.T) {
	w := newWorld()
	w.onKernel(newestKernel)
	// The plugin is missing: dnf exits 2, which is neither "no" (0) nor "yes" (1).
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{ExitCode: 2, Stderr: []byte("No such command: needs-restarting\n")})
	if _, _, err := Verdict(context.Background(), w.env()); err == nil {
		t.Fatal("an unreadable verdict must be an error, never 'no reboot needed'")
	}
}

func TestUpdateOnlyNeverReachesAPowerStepAndPrintsOneVerdictLine(t *testing.T) {
	w := newWorld()
	w.onKernel(newestKernel)
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{})
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), nil)
	if code != 0 {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
	for _, l := range w.lines() {
		for _, banned := range []string{"shutdown", "systemctl reboot", "systemctl poweroff", "systemctl halt", "reboot", "poweroff"} {
			if strings.HasPrefix(l, banned) {
				t.Fatalf("update-only reached the power step: %q (calls %v)", l, w.lines())
			}
		}
	}
	if w.out.String() != "REBOOT-NEEDED: no\n" {
		t.Fatalf("stdout must be the one verdict line and nothing else, got %q", w.out.String())
	}
}

func TestAnUnreadableVerdictIsSaidAsUnknownAndFailsTheRun(t *testing.T) {
	w := newWorld()
	w.onKernel(newestKernel)
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{ExitCode: 2, Stderr: []byte("No such command\n")})
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), nil)
	if code == 0 {
		t.Fatal("a verdict that cannot be found out must not exit 0")
	}
	if w.out.String() != "REBOOT-NEEDED: unknown (see the error above)\n" {
		t.Fatalf("stdout %q", w.out.String())
	}
}

func TestAnActivatingAkmodsUnitIsABuildInProgress(t *testing.T) {
	w := newWorld()
	w.fake.On([]string{"systemctl", "is-active", "akmods"}, execx.Result{Stdout: []byte("activating\n"), ExitCode: 3})
	slept := 0
	env := w.env()
	env.Sleep = func(time.Duration) { slept++ }
	Run(context.Background(), env, Options{User: "alice"})
	if slept != 60 {
		t.Fatalf("an activating unit is a build: polled %d times, want 60", slept)
	}
}

func TestAFailedStepMakesUpdateOnlyExitNonZeroButStillSaysTheVerdict(t *testing.T) {
	w := newWorld()
	w.onKernel(newestKernel)
	w.fake.On([]string{"dnf", "needs-restarting", "-r"}, execx.Result{})
	w.fake.On([]string{"dnf", "-y", "upgrade"}, execx.Result{ExitCode: 1})
	code := App{Env: w.env(), IsRoot: true}.Run(context.Background(), nil)
	if code == 0 {
		t.Fatal("a failed dnf upgrade must not exit 0")
	}
	if !strings.Contains(w.out.String(), "REBOOT-NEEDED:") || !strings.Contains(w.errOut.String(), "dnf upgrade") {
		t.Fatalf("stdout %q stderr %q", w.out.String(), w.errOut.String())
	}
}

func TestUpdateOnlyRefusesToRunAsRootWithNoInvokingUser(t *testing.T) {
	w := newWorld()
	env := w.env()
	env.Getenv = func(string) string { return "" }
	if code := (App{Env: env, IsRoot: true}).Run(context.Background(), nil); code == 0 {
		t.Fatal("no SUDO_USER: the user steps have no user to run as")
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("nothing may run before the refusal: %v", w.lines())
	}
}

func TestAUserWhoIsNotRootHandsTheRunToSudoByTheInstalledPath(t *testing.T) {
	w := newWorld()
	code := App{Env: w.env(), IsRoot: false}.Run(context.Background(), nil)
	if code != 0 {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
	if got := w.lines(); len(got) != 1 || got[0] != "sudo -n "+InstalledPath {
		t.Fatalf("the only call must be sudo on the installed path, got %v", got)
	}
}

func TestTheRootRunsExitCodeIsTheUsersExitCode(t *testing.T) {
	w := newWorld()
	w.fake.On([]string{"sudo", "-n", InstalledPath}, execx.Result{ExitCode: 1})
	if code := (App{Env: w.env(), IsRoot: false}).Run(context.Background(), nil); code != term.FromChild(1) {
		t.Fatalf("exit %d, want the child's failure carried", code)
	}
}

func TestUpdateOnlyTakesNoArgumentsButHelp(t *testing.T) {
	w := newWorld()
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--in", "5"}); code == 0 {
		t.Fatal("--in belongs to the shutdown tools, not update-only")
	}
	if code := (App{Env: w.env(), IsRoot: true}).Run(context.Background(), []string{"--help"}); code != 0 {
		t.Fatalf("--help exit %d", code)
	}
	if len(w.fake.Calls()) != 0 {
		t.Fatalf("usage errors and help run nothing: %v", w.lines())
	}
}
