// Package sysupdate is the update half of the desktop's update tools (issue #600): firmware, dnf,
// Flatpak, pipx and the Rust toolchain, then the kernel module builds, in one ordered list, and
// the verdict on whether the machine now needs a reboot. It never shuts down or reboots anything:
// a tool that wants the machine down does that itself, after Run. Today only update-only calls
// it; shutdown-with-update still carries its own copy of the steps, to be pointed here. Tidy
// (update-only --tidy) is the clean-up shutdown-with-update runs after its updates (Plan 00289).
// The dnf upgrade holds the kernel back while /boot is under its kernel floor (internal/bootfloor), and
// update-only --boot-floor is the same check for the dnf actions hook to run.
// Everything but the verdict goes to stderr, so stdout is the one verdict line.
package sysupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/bootfloor"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/diskspace"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/systemd"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	// JournalTag is the tag every failure is journalled under; the next boot's host-health
	// report shows its user.err lines (helpers/host_health/probe_results.py).
	JournalTag = "shutdown-with-update"
	// akmodsPolls bounds the wait for kernel module builds: sixty polls of five seconds.
	akmodsPolls = 60
	akmodsEvery = 5 * time.Second
)

// Env is everything a run touches outside its own memory.
type Env struct {
	Runner execx.Runner
	// Sudo runs the steps that belong to the desktop user, and the hand-off to root for a
	// user who is not root yet; it streams to the same Stdout and Stderr.
	Sudo     *sudo.Sudo
	Stdout   io.Writer
	Stderr   io.Writer
	LookPath func(string) (string, error)
	Sleep    func(time.Duration)
	Getenv   func(string) string
	// ReadFile and Statfs are what Tidy reads: the journal's cap, the mount table and each
	// filesystem's free space.
	ReadFile func(string) ([]byte, error)
	Statfs   func(string) (Space, error)
	// BootFiles lists /boot, whose kernel sets size the floor its free space is judged by.
	BootFiles func(string) ([]bootfloor.File, error)
}

// OSEnv is the real machine: real programs, the process's streams and clock.
func OSEnv() Env {
	r := execx.OS{}
	return Env{
		Runner: r, Sudo: sudo.New(r, term.New()), Stdout: os.Stdout, Stderr: os.Stderr,
		LookPath: exec.LookPath, Sleep: sleep, Getenv: os.Getenv, ReadFile: readFile, Statfs: diskspace.Statfs,
		BootFiles: bootfloor.ReadDir,
	}
}

// sleep is the real side of Env.Sleep.
func sleep(d time.Duration) { time.Sleep(d) }

// Options say who the user steps run as and how a failed dnf is judged.
type Options struct {
	// User is the desktop user whose Flatpaks, pipx tools and Rust toolchain are updated;
	// those steps run as that user, never as root.
	User string
	// Strict stops the run at a failed dnf upgrade; otherwise it is listed and the run goes on.
	Strict bool
}

// Result is what a run did: the steps that failed, and whether a strict run stopped early.
type Result struct {
	Failed    []string
	DNFFailed bool
	Stopped   bool
}

type run struct {
	env  Env
	opts Options
	res  Result
	say  term.Printer
}

// Run does every update step in order. A failed step is said, journalled and listed, and the
// run goes on, except that a strict run stops at a failed dnf upgrade.
func Run(ctx context.Context, env Env, opts Options) Result {
	r := &run{env: env, opts: opts}
	r.say.Print(env.Stderr, "Starting firmware updates...\n")
	r.firmware(ctx, "firmware refresh", "refresh", "--force")
	// --no-reboot-check: -y would otherwise answer fwupdmgr's own "restart now?" with yes, and
	// this run must never take the machine down.
	r.firmware(ctx, "firmware update", "update", "-y", "--no-reboot-check")

	r.say.Print(env.Stderr, "Starting system package updates...\n")
	// Below the /boot floor the kernel is held back and the rest still updates.
	if !r.dnfUpgrade(ctx) && opts.Strict {
		r.res.Stopped = true
		return r.res
	}
	r.flatpaks(ctx)
	for _, tool := range []struct{ name, line string }{{"pipx", "pipx upgrade-all"}, {"rustup", "rustup update"}} {
		r.userTool(ctx, tool.name, tool.line)
	}
	r.say.Print(env.Stderr, "Updates complete. Checking for kernel module builds...\n")
	r.waitForAkmods(ctx)
	return r.res
}

// skipUnavailable is dnf's flag to leave out a package whose repository cannot supply it, which
// is what stops a whole upgrade when one enabled repository is unreachable or has gone stale.
const skipUnavailable = "--skip-unavailable"

// dnfUpgrade runs the system upgrade and says whether it succeeded. A failed upgrade is listed;
// a loose run then tries once more with skipUnavailable, on the same argv (so a kernel held back
// below the /boot floor stays held back), so one unavailable package cannot stop every other
// update. That retry is listed too if it fails, and sets DNFFailed. A strict run never retries:
// it stops at the first failure, and so does a run whose context is already cancelled (a signal
// or a shutdown arriving), which must not start a second dnf. The retry is not a diagnosis: it
// fires on any failure, and for a cause the flag does not touch (a full disk, a broken
// transaction) it fails again harmlessly and the second failure is listed too.
func (r *run) dnfUpgrade(ctx context.Context) bool {
	args := r.upgradeArgs(ctx)
	err := r.stream(ctx, execx.Cmd{Name: "dnf", Args: args})
	if err == nil {
		return true
	}
	r.failed("dnf upgrade", err)
	if r.opts.Strict || ctx.Err() != nil {
		r.res.DNFFailed = true
		return false
	}
	r.say.Print(r.env.Stderr, "Retrying the upgrade once with "+skipUnavailable+"...\n")
	retry := append(append([]string{}, args...), skipUnavailable)
	if err := r.stream(ctx, execx.Cmd{Name: "dnf", Args: retry}); err != nil {
		r.res.DNFFailed = true
		r.failed("dnf upgrade "+skipUnavailable, err)
		return false
	}
	// dnf's own output above names the packages and the repository; this says there are some.
	r.say.Print(r.env.Stderr, "Warning: packages from an unavailable repository were left out of this upgrade; dnf's output above names them.\n")
	r.Journal(ctx, "dnf upgrade retried with "+skipUnavailable+": unavailable packages were left out")
	return true
}

// stream runs a command with its output on this run's own streams.
func (r *run) stream(ctx context.Context, c execx.Cmd) error {
	c.Stdout, c.Stderr = r.env.Stderr, r.env.Stderr
	if _, err := r.env.Runner.Run(ctx, c); err != nil {
		return fmt.Errorf("%s: %w", c.Name, err)
	}
	return nil
}

// failed lists a step as failed, says so and journals it. A journal that cannot be written is
// said and does not stop the run.
func (r *run) failed(step string, cause error) {
	r.res.Failed = append(r.res.Failed, step)
	r.say.Print(r.env.Stderr, fmt.Sprintf("Warning: %s failed (%v), continuing...\n", step, cause))
	r.Journal(context.Background(), fmt.Sprintf("%s failed: %v", step, cause))
}

// Journal records one problem where the next boot reads it.
func (r *run) Journal(ctx context.Context, text string) {
	Journal(ctx, r.env, text)
}

// Journal writes one user.err line under JournalTag; a journal that cannot be written is said
// on stderr, since the text itself has already been printed.
func Journal(ctx context.Context, env Env, text string) {
	_, err := env.Runner.Run(ctx, execx.Cmd{Name: "logger", Args: []string{"-t", JournalTag, "-p", "user.err", "--", text}})
	if err != nil {
		var p term.Printer
		p.Print(env.Stderr, fmt.Sprintf("Warning: could not record this in the system journal (%v): %s\n", err, text))
	}
}

// firmware runs one fwupdmgr step; its exit 2 means there was nothing to do.
func (r *run) firmware(ctx context.Context, step string, args ...string) {
	err := r.stream(ctx, execx.Cmd{Name: "fwupdmgr", Args: args})
	if err == nil {
		return
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Code == 2 && exit.Signal == 0 {
		return
	}
	r.failed(step, err)
}

// flatpaks updates and prunes the system Flatpaks, then the user's. Updating alone never removes
// the runtime it superseded, so the prune runs after the update.
func (r *run) flatpaks(ctx context.Context) {
	r.say.Print(r.env.Stderr, "Starting Flatpak updates...\n")
	if _, err := r.env.LookPath("flatpak"); errors.Is(err, exec.ErrNotFound) {
		r.say.Print(r.env.Stderr, "flatpak not installed, skipping.\n")
		return
	} else if err != nil {
		r.failed("Flatpak lookup", err)
		return
	}
	system := func(args ...string) func() error {
		return func() error { return r.stream(ctx, execx.Cmd{Name: "flatpak", Args: args}) }
	}
	asUser := func(args ...string) func() error {
		return func() error {
			return r.env.Sudo.Run(ctx, append([]string{"-u", r.opts.User, "-H", "flatpak"}, args...)...)
		}
	}
	steps := []struct {
		name string
		do   func() error
	}{
		{"system Flatpak update", system("update", "--system", "-y")},
		{"system Flatpak cleanup", system("uninstall", "--system", "--unused", "-y")},
		{"user Flatpak update", asUser("update", "--user", "-y")},
		{"user Flatpak cleanup", asUser("uninstall", "--user", "--unused", "-y")},
	}
	for _, s := range steps {
		if err := s.do(); err != nil {
			r.failed(s.name, err)
		}
	}
}

// userToolAbsent is the probe's status for a tool the user does not have. Neither sudo (1) nor
// bash (2, 126, 127) ends with it, so any other non-zero exit is the probe failing (issue #719).
const userToolAbsent = 3

// userTool runs one tool that lives in the user's home, as that user, through a login shell so
// its own PATH finds it. A tool the user does not have is skipped, not failed; a probe that
// could not answer fails the step.
func (r *run) userTool(ctx context.Context, name, line string) {
	r.say.Print(r.env.Stderr, fmt.Sprintf("Starting %s updates...\n", name))
	probe := fmt.Sprintf("command -v %s >/dev/null || exit %d", name, userToolAbsent)
	if _, err := r.env.Sudo.Capture(ctx, "-u", r.opts.User, "-H", "bash", "-lc", probe); err != nil {
		if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 && exit.Code == userToolAbsent {
			r.say.Print(r.env.Stderr, fmt.Sprintf("%s not installed for %s, skipping.\n", name, r.opts.User))
			return
		}
		r.failed(line, err)
		return
	}
	if err := r.env.Sudo.Run(ctx, "-u", r.opts.User, "-H", "bash", "-lc", line); err != nil {
		r.failed(line, err)
	}
}

// pgrepNoMatch is pgrep's status when no process matches.
const pgrepNoMatch = 1

// akmodsBuilding is true while the akmods process exists or its unit is activating (a oneshot
// unit is activating for as long as its build runs).
func (r *run) akmodsBuilding(ctx context.Context) (bool, error) {
	_, err := r.env.Runner.Run(ctx, execx.Cmd{Name: "pgrep", Args: []string{"-f", "[a]kmods"}})
	if err == nil {
		return true, nil
	}
	// pgrep exits 1 for no match; 2 and 3 are a pattern or a process table it could not read.
	if exit, ok := errors.AsType[*execx.ExitError](err); !ok || exit.Signal != 0 || exit.Code != pgrepNoMatch {
		return false, fmt.Errorf("pgrep akmods: %w", err)
	}
	state, err := (&systemd.Systemd{Runner: r.env.Runner}).UnitState(ctx, "akmods")
	if err != nil {
		return false, fmt.Errorf("akmods unit state: %w", err)
	}
	return state == systemd.StateWord("activating"), nil
}

// waitForAkmods gives kernel module builds up to five minutes, so a reboot never lands on a
// kernel whose modules are half built. A question about the builds that cannot be answered is
// said and ends the wait; the verdict still follows.
func (r *run) waitForAkmods(ctx context.Context) {
	for polls := 0; polls < akmodsPolls; polls++ {
		building, err := r.akmodsBuilding(ctx)
		if err != nil {
			r.failed("kernel module build check", err)
			return
		}
		if !building {
			return
		}
		if polls == 0 {
			r.say.Print(r.env.Stderr, "Waiting for akmods to complete kernel module builds...\n")
		}
		r.env.Sleep(akmodsEvery)
	}
	r.say.Print(r.env.Stderr, "Warning: akmods took longer than 5 minutes, proceeding anyway\n")
}

// Verdict says whether the machine needs a reboot now, and why. A new kernel installed beside
// the running one is a reboot; so is anything `dnf needs-restarting -r` names (core libraries,
// firmware). A question that cannot be answered is an error, never "no".
func Verdict(ctx context.Context, env Env) (bool, string, error) {
	running, err := firstLine(ctx, env, execx.Cmd{Name: "uname", Args: []string{"-r"}})
	if err != nil {
		return false, "", err
	}
	newest, err := firstLine(ctx, env, execx.Cmd{Name: "rpm", Args: []string{"-q", "kernel-core", "--last"}})
	if err != nil {
		return false, "", err
	}
	fields := strings.Fields(newest)
	if len(fields) == 0 {
		return false, "", errors.New("rpm named no installed kernel")
	}
	installed := strings.TrimPrefix(fields[0], "kernel-core-")
	if installed != running {
		return true, fmt.Sprintf("the newest installed kernel is %s and %s is running", installed, running), nil
	}
	res, err := env.Runner.Run(ctx, execx.Cmd{Name: "dnf", Args: []string{"needs-restarting", "-r"}})
	if err == nil {
		return false, "", nil
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Code == 1 && exit.Signal == 0 {
		return true, firstNonEmpty(string(res.Stdout)), nil
	}
	return false, "", fmt.Errorf("dnf needs-restarting -r gave no answer: %w", err)
}

func firstLine(ctx context.Context, env Env, c execx.Cmd) (string, error) {
	res, err := env.Runner.Run(ctx, c)
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", c.Name, strings.Join(c.Args, " "), err)
	}
	return firstNonEmpty(string(res.Stdout)), nil
}

func firstNonEmpty(s string) string {
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}
