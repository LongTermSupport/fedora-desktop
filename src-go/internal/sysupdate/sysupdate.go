// Package sysupdate is the update half of the desktop's update tools (issue #600): firmware, dnf,
// Flatpak, pipx and the Rust toolchain, then the kernel module builds, in one ordered list that
// every caller shares, and the verdict on whether the machine now needs a reboot. It never shuts
// down or reboots anything: the tool that wants the machine down does that itself, after Run.
package sysupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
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
	Runner   execx.Runner
	Stdout   io.Writer
	Stderr   io.Writer
	LookPath func(string) (string, error)
	Sleep    func(time.Duration)
	Getenv   func(string) string
}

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
	r.say.Print(env.Stdout, "Starting firmware updates...\n")
	r.firmware(ctx, "firmware refresh", "refresh", "--force")
	r.firmware(ctx, "firmware update", "update", "-y")

	r.say.Print(env.Stdout, "Starting system package updates...\n")
	if err := r.stream(ctx, execx.Cmd{Name: "dnf", Args: []string{"-y", "upgrade"}}); err != nil {
		r.res.DNFFailed = true
		r.failed("dnf upgrade")
		if opts.Strict {
			r.res.Stopped = true
			return r.res
		}
	}
	r.flatpaks(ctx)
	for _, tool := range []struct{ name, line string }{{"pipx", "pipx upgrade-all"}, {"rustup", "rustup update"}} {
		r.userTool(ctx, tool.name, tool.line)
	}
	r.say.Print(env.Stdout, "Updates complete. Checking for kernel module builds...\n")
	r.waitForAkmods(ctx)
	return r.res
}

// stream runs a command with its output on this run's own streams.
func (r *run) stream(ctx context.Context, c execx.Cmd) error {
	c.Stdout, c.Stderr = r.env.Stdout, r.env.Stderr
	if _, err := r.env.Runner.Run(ctx, c); err != nil {
		return fmt.Errorf("%s: %w", c.Name, err)
	}
	return nil
}

// failed lists a step as failed, says so and journals it. A journal that cannot be written is
// said and does not stop the run.
func (r *run) failed(step string) {
	r.res.Failed = append(r.res.Failed, step)
	r.say.Print(r.env.Stderr, fmt.Sprintf("Warning: %s failed, continuing...\n", step))
	r.Journal(context.Background(), step+" failed")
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
		p.Print(env.Stderr, fmt.Sprintf("Warning: could not record this in the system journal: %s\n", text))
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
	r.failed(step)
}

// flatpaks updates and prunes the system Flatpaks, then the user's. Updating alone never removes
// the runtime it superseded, so the prune runs after the update.
func (r *run) flatpaks(ctx context.Context) {
	r.say.Print(r.env.Stdout, "Starting Flatpak updates...\n")
	if _, err := r.env.LookPath("flatpak"); err != nil {
		r.say.Print(r.env.Stdout, "flatpak not installed, skipping.\n")
		return
	}
	asUser := func(args ...string) execx.Cmd {
		return execx.Cmd{Name: "sudo", Args: append([]string{"-u", r.opts.User, "-H", "flatpak"}, args...)}
	}
	steps := []struct {
		name string
		cmd  execx.Cmd
	}{
		{"system Flatpak update", execx.Cmd{Name: "flatpak", Args: []string{"update", "--system", "-y"}}},
		{"system Flatpak cleanup", execx.Cmd{Name: "flatpak", Args: []string{"uninstall", "--system", "--unused", "-y"}}},
		{"user Flatpak update", asUser("update", "--user", "-y")},
		{"user Flatpak cleanup", asUser("uninstall", "--user", "--unused", "-y")},
	}
	for _, s := range steps {
		if err := r.stream(ctx, s.cmd); err != nil {
			r.failed(s.name)
		}
	}
}

// userTool runs one tool that lives in the user's home, as that user, through a login shell so
// its own PATH finds it. A tool the user does not have is skipped, not failed.
func (r *run) userTool(ctx context.Context, name, line string) {
	r.say.Print(r.env.Stdout, fmt.Sprintf("Starting %s updates...\n", name))
	login := func(script string) execx.Cmd {
		return execx.Cmd{Name: "sudo", Args: []string{"-u", r.opts.User, "-H", "bash", "-lc", script}}
	}
	if _, err := r.env.Runner.Run(ctx, login("command -v "+name+" >/dev/null")); err != nil {
		if execx.ExitedNonZero(err) {
			r.say.Print(r.env.Stdout, fmt.Sprintf("%s not installed for %s, skipping.\n", name, r.opts.User))
			return
		}
		r.failed(line)
		return
	}
	if err := r.stream(ctx, login(line)); err != nil {
		r.failed(line)
	}
}

// akmodsBuilding is true while the akmods process exists or its unit says it is building.
func (r *run) akmodsBuilding(ctx context.Context) bool {
	if _, err := r.env.Runner.Run(ctx, execx.Cmd{Name: "pgrep", Args: []string{"-f", "[a]kmods"}}); err == nil {
		return true
	}
	// `systemctl status` exits non-zero for an inactive unit; its text is the answer.
	res, err := r.env.Runner.Run(ctx, execx.Cmd{Name: "systemctl", Args: []string{"status", "akmods"}})
	if err != nil && !execx.ExitedNonZero(err) {
		return false
	}
	return strings.Contains(string(res.Stdout)+string(res.Stderr), "Building")
}

// waitForAkmods gives kernel module builds up to five minutes, so a reboot never lands on a
// kernel whose modules are half built.
func (r *run) waitForAkmods(ctx context.Context) {
	if !r.akmodsBuilding(ctx) {
		return
	}
	r.say.Print(r.env.Stdout, "Waiting for akmods to complete kernel module builds...\n")
	polls := 0
	for r.akmodsBuilding(ctx) && polls < akmodsPolls {
		r.env.Sleep(akmodsEvery)
		polls++
	}
	if polls >= akmodsPolls {
		r.say.Print(r.env.Stderr, "Warning: akmods took longer than 5 minutes, proceeding anyway\n")
	}
}

// Verdict says whether the machine needs a reboot now, and why. A new kernel installed beside
// the running one is a reboot; so is anything `dnf needs-restarting -r` names (core libraries,
// firmware). A question that cannot be answered is an error, never "no".
func Verdict(ctx context.Context, env Env) (bool, string, error) {
	running, err := firstLine(ctx, env, "uname", "-r")
	if err != nil {
		return false, "", err
	}
	newest, err := firstLine(ctx, env, "rpm", "-q", "kernel-core", "--last")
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

func firstLine(ctx context.Context, env Env, name string, args ...string) (string, error) {
	res, err := env.Runner.Run(ctx, execx.Cmd{Name: name, Args: args})
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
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
