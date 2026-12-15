// Package diskalert is the always-on disk alert (issue #654): each run measures every local
// writable filesystem and, for one at or over the threshold, writes a journal line and raises a
// critical desktop notice to the person logged in. A filesystem is notified once per crossing,
// and again every Repeat while it stays over the line; one that falls Rearm points below the
// line leaves the state, so its next crossing notifies at once (a disk hovering at the line is
// not announced on every small dip). With no notification server on the session bus (nobody
// logged in to a desktop) the journal line alone is written and the notice waits for the first
// run that has one. A filesystem none of whose mount points this user can reach (another
// account's removable media) is journalled and named in the run's last line, and not judged. A filesystem that cannot be measured otherwise, a notice that does
// not go and a state that cannot be read or written each fail the run, after every other
// filesystem has been judged, so one fault never hides a full disk. Every run ends with a line
// saying how many filesystems it judged.
//
// The user unit fd-disk-alert.service runs it hourly (play-systemd-user-tweaks.yml); its stderr
// is the journal of that unit.
package diskalert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/diskspace"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Repeat is how long a filesystem still over the line stays quiet after its last notice.
const Repeat = 6 * time.Hour

// Rearm is how many points under the line a notified filesystem must fall before its next
// crossing is a new one.
const Rearm = 5

const usage = `Usage: _fd-disk-alert --threshold PERCENT

Measures every local writable filesystem. One at or over PERCENT used (1-99) is written to
the journal and, when a graphical session is running, announced by a critical desktop notice:
once per crossing, then again every 6 hours while it stays over the line.

Run hourly by the user unit fd-disk-alert.service; the threshold is disk_alert_threshold_percent
in host_vars (play-basic-configs.yml).
`

// Env is the machine the alert reads and acts on.
type Env struct {
	Runner         execx.Runner
	Stdout, Stderr io.Writer
	ReadFile       func(string) ([]byte, error)
	WriteFile      func(string, []byte) error
	Statfs         func(string) (diskspace.Space, error)
	Getenv         func(string) string
	Now            func() time.Time
}

// OSEnv is the real machine.
func OSEnv() Env {
	return Env{
		Runner: execx.OS{}, Stdout: os.Stdout, Stderr: os.Stderr,
		ReadFile: os.ReadFile, WriteFile: writeState, Statfs: diskspace.Statfs,
		Getenv: os.Getenv, Now: time.Now,
	}
}

// writeState is the real side of Env.WriteFile: the directory made private if absent, the file
// replaced whole.
func writeState(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return fmt.Errorf("make the state directory: %w", err)
	}
	if err := fsx.WriteAtomic(name, "disk alert state", data, 0o600); err != nil {
		return fmt.Errorf("write the disk alert state: %w", err)
	}
	return nil
}

// App is the command.
type App struct{ Env Env }

// Run parses the arguments and judges the disks once.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	threshold, help, err := parse(args)
	if help {
		if _, err := io.WriteString(a.Env.Stdout, usage); err != nil {
			return term.ExitFailure
		}
		return term.ExitOK
	}
	if err != nil {
		a.say("%v", err)
		a.say("%s", usage)
		return term.ExitUsage
	}
	if !a.judge(ctx, threshold) {
		return term.ExitFailure
	}
	return term.ExitOK
}

func parse(args []string) (threshold uint64, help bool, err error) {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		return 0, true, nil
	}
	if len(args) != 2 || args[0] != "--threshold" {
		return 0, false, errors.New("usage: --threshold PERCENT, and nothing else")
	}
	n, err := strconv.ParseUint(args[1], 10, 8)
	if err != nil || n < 1 || n > 99 {
		return 0, false, fmt.Errorf("--threshold %q is not a whole percent from 1 to 99", args[1])
	}
	return n, false, nil
}

// notice is one filesystem due a desktop notice.
type notice struct{ mount, line string }

func (a App) judge(ctx context.Context, threshold uint64) bool {
	env := a.Env
	path, err := stateFile(env)
	if err != nil {
		a.say("%v", err)
		return false
	}
	var failed []error
	state, err := readState(env, path)
	if err != nil {
		failed = append(failed, err)
	}
	table, err := env.ReadFile(diskspace.MountInfo)
	if err != nil {
		a.say("read the mount table: %v", err)
		return false
	}
	devices := diskspace.LocalDevices(string(table))
	if len(devices) == 0 {
		a.say("%s lists no local writable filesystem to judge", diskspace.MountInfo)
		return false
	}
	r := round{threshold: threshold, now: env.Now(), state: state, next: map[string]time.Time{}, failed: failed}
	for _, points := range devices {
		a.judgeOne(&r, points)
	}
	r.failed = append(r.failed, a.announce(ctx, r.due, r.now, r.next)...)
	if err := writeStateMap(env, path, r.next); err != nil {
		r.failed = append(r.failed, err)
	}
	for _, err := range r.failed {
		a.say("failed: %v", err)
	}
	summary := fmt.Sprintf("%d of %d filesystems judged, %d at or over %d%%", r.judged, len(devices), r.over, threshold)
	if len(r.unreadable) > 0 {
		summary += fmt.Sprintf("; not readable by this user, so not judged: %s", strings.Join(r.unreadable, ", "))
	}
	a.say("%s", summary)
	return len(r.failed) == 0
}

// round is one run's judgement: the state read, the state to write, the notices due, the
// failures and the counts.
type round struct {
	threshold    uint64
	now          time.Time
	state, next  map[string]time.Time
	due          []notice
	failed       []error
	unreadable   []string
	judged, over int
}

// measure is the first of a device's mount points this user can reach, and its space. Only a
// device every point of which is refused with a permission error is unreadable (ok false, no
// error); any other error ends the search.
func (a App) measure(points []string) (mount string, s diskspace.Space, ok bool, err error) {
	for _, point := range points {
		s, err := a.Env.Statfs(point)
		if errors.Is(err, fs.ErrPermission) {
			continue
		}
		if err != nil {
			return point, diskspace.Space{}, false, err
		}
		return point, s, true, nil
	}
	return points[0], diskspace.Space{}, false, nil
}

// judgeOne measures one device through the first of its mount points this user can reach and
// records its verdict in the round.
func (a App) judgeOne(r *round, points []string) {
	mount, s, ok, err := a.measure(points)
	last, seen := r.state[mount]
	if err == nil && !ok {
		a.say("%s is not readable by this user: not judged", strings.Join(points, ", "))
		r.unreadable = append(r.unreadable, mount)
		return
	}
	if err != nil {
		r.failed = append(r.failed, err)
		if seen {
			r.next[mount] = last
		}
		return
	}
	r.judged++
	if !s.AtLeast(r.threshold) {
		if seen && !rearmed(s, r.threshold) {
			r.next[mount] = last
		}
		return
	}
	r.over++
	line := fmt.Sprintf("%s is %d%% full (%.1f GiB free of %.1f GiB)", mount, s.UsedPercent(), diskspace.GiB(s.Free), diskspace.GiB(s.Total))
	if seen {
		r.next[mount] = last
		if r.now.Sub(last) < Repeat {
			a.say("%s; notified at %s, again from %s", line, last.Format(time.RFC3339), last.Add(Repeat).Format(time.RFC3339))
			return
		}
	}
	a.say("%s", line)
	r.due = append(r.due, notice{mount: mount, line: line})
}

// rearmed is whether a notified filesystem has fallen Rearm points under the line, so that its
// next crossing is a new one.
func rearmed(s diskspace.Space, threshold uint64) bool {
	line := uint64(1)
	if threshold > Rearm {
		line = threshold - Rearm + 1
	}
	return !s.AtLeast(line)
}

// announce raises the notices due, when someone is there to see them, and records each one sent.
func (a App) announce(ctx context.Context, due []notice, now time.Time, next map[string]time.Time) []error {
	if len(due) == 0 {
		return nil
	}
	present, err := a.notifierPresent(ctx)
	if err != nil {
		return []error{err}
	}
	if !present {
		a.say("no graphical session (no notification server on the session bus): the notice waits for the first run that has one")
		return nil
	}
	var failed []error
	for _, n := range due {
		_, err := a.Env.Runner.Run(ctx, execx.Cmd{Name: "notify-send", Args: []string{
			"--urgency=critical", "--app-name=fedora-desktop", "Disk nearly full",
			n.line + ". Run reclaim to see what can go.",
		}})
		if err != nil {
			failed = append(failed, fmt.Errorf("notice for %s: %w", n.mount, err))
			continue
		}
		next[n.mount] = now
	}
	return failed
}

// notifierPresent asks the session bus whether anything holds the notification service's name.
// GNOME Shell holds it only while someone is logged in to a desktop, so a lingering user manager
// with nobody logged in answers no, and notify-send is never run where it could only fail.
func (a App) notifierPresent(ctx context.Context) (bool, error) {
	res, err := a.Env.Runner.Run(ctx, execx.Cmd{Name: "gdbus", Args: []string{
		"call", "--session", "--dest", "org.freedesktop.DBus", "--object-path", "/org/freedesktop/DBus",
		"--method", "org.freedesktop.DBus.NameHasOwner", "org.freedesktop.Notifications",
	}})
	if err != nil {
		return false, fmt.Errorf("ask the session bus for a notification server: %w", err)
	}
	switch answer := strings.TrimSpace(string(res.Stdout)); answer {
	case "(true,)":
		return true, nil
	case "(false,)":
		return false, nil
	default:
		return false, fmt.Errorf("ask the session bus for a notification server: unexpected answer %q", answer)
	}
}

// stateFile is where the time of each last notice is kept: XDG_STATE_HOME, else ~/.local/state.
func stateFile(env Env) (string, error) {
	dir := env.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(dir) {
		home := env.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return "", errors.New("neither XDG_STATE_HOME nor HOME is an absolute path: nowhere to keep the alert state")
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "fedora-desktop", "disk-alert.json"), nil
}

// readState is the last notice of each filesystem; no file yet is no notice yet. A state that
// cannot be read is returned empty with its error, so every full disk is announced again.
func readState(env Env, path string) (map[string]time.Time, error) {
	state := map[string]time.Time{}
	data, err := env.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, fmt.Errorf("read the alert state %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return map[string]time.Time{}, fmt.Errorf("the alert state %s is not readable (it is written fresh now): %w", path, err)
	}
	return state, nil
}

func writeStateMap(env Env, path string, state map[string]time.Time) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the alert state: %w", err)
	}
	if err := env.WriteFile(path, append(data, '\n')); err != nil {
		return fmt.Errorf("write the alert state %s: %w", path, err)
	}
	return nil
}

// say writes one line to stderr, which the unit keeps in the journal. A stderr that cannot be
// written has nowhere left to report to.
func (a App) say(format string, args ...any) {
	if _, err := fmt.Fprintf(a.Env.Stderr, "disk-alert: "+format+"\n", args...); err != nil {
		return
	}
}
