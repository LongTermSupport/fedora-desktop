// Package seatsoak is the host test that an LXC seat's hooks daemon stays up (issue #531): a
// throwaway container with an agent user whose uid is not 1000, a checkout of this repository
// at a path long enough that the daemon's sockets fall back to its runtime directory, and the
// v2 session unit's own text (unit.Render: user, runtime directory, environment) with a
// session that provisions the daemon and starts it every ten seconds, as hooks do. The daemon's
// status is then sampled for at least two minutes from the session's environment and through
// the seat document's maintenance command, and the run fails if the PID changes, the daemon is
// not running, its socket is missing or its listeners fall short of the wired total. The
// container is destroyed on every exit path.
//
// It runs on the host, as the desktop user with sudo, never in CI: the lxchost-tagged test in
// this package (host_lxchost_test.go) is its entry point. Everything else here is pure over an
// execx.Runner and is unit tested through execx.Fake.
package seatsoak

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/clock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/guestfacts"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/unit"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// The throwaway seat. The checkout path is long enough that the daemon's event socket
// directory overflows AF_UNIX and falls back to the runtime directory, the case issue #531 hit.
const (
	Container = "t531-seat-soak"
	Agent     = "agent"
	AgentUID  = 2531
	Home      = "/home/" + Agent
	Checkout  = Home + "/src/t531-a-checkout-path-long-enough-to-need-the-short-socket-fallback"
	team      = "soak"
	seat      = 1
	guestPath = "/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin"
	// sessionScript is the session's program, below the checkout's gitignored untracked/.
	sessionScript = "untracked/t531/session.bash"
	statusFile    = "untracked/t531/session-status.txt"
	provisionLog  = "untracked/t531/provision.log"
	// MinSoak is the shortest soak that judges anything (the issue's daemon died at ~27 s).
	MinSoak = 2 * time.Minute
)

// ErrRefused is a run that would touch something not its own, or could not judge.
var ErrRefused = errors.New("seatsoak: refused")

// ErrStaleEnvMissed is a seeded stale daemon env file the seat check did not refuse.
var ErrStaleEnvMissed = errors.New("seatsoak: the seat check passed a stale daemon env file")

// staleEnv is what an install under another uid leaves in a checkout's daemon env file
// (issue #531): a socket under that uid's runtime directory.
const staleEnv = "# left by an install under another uid\nexport CLAUDE_HOOKS_SOCKET_PATH=/run/user/1000/hooks-daemon-0a1b2c3d-4e5f6a.sock\n"

// ErrNotReady is a daemon that never answered RUNNING to the maintenance command.
var ErrNotReady = errors.New("seatsoak: the seat's hooks daemon never came up")

// Config is one run: the download template's Fedora release and architecture, the repository to
// clone, the soak and how often it samples, how long the daemon may take to come up, and where
// progress is written.
type Config struct {
	Release, Arch string
	CloneURL      string
	Soak, Every   time.Duration
	Ready         time.Duration
	Log           io.Writer
}

// CloneURL is this repository, public, which the seat checks out.
const CloneURL = "https://github.com/LongTermSupport/fedora-desktop.git"

// HostConfig is the run for this host: a container of the host's Fedora release (VERSION_ID of
// its os-release) and Go architecture (the download template's names for amd64 and arm64), a
// three-minute soak sampled every ten seconds, and twenty minutes for the daemon to be
// provisioned and come up.
func HostConfig(osRelease, goarch string, log io.Writer) (Config, error) {
	for line := range strings.Lines(osRelease) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "VERSION_ID="); ok && strings.Trim(v, `"`) != "" {
			return Config{
				Release: strings.Trim(v, `"`), Arch: goarch, CloneURL: CloneURL,
				Soak: 3 * time.Minute, Every: 10 * time.Second, Ready: 20 * time.Minute, Log: log,
			}, nil
		}
	}
	return Config{}, fmt.Errorf("%w: the host's os-release has no VERSION_ID", ErrRefused)
}

// Root runs a command as root ("sudo -n"), with its stdin: internal/sudo's Sudo.
type Root interface {
	CaptureIn(ctx context.Context, stdin io.Reader, argv ...string) (execx.Result, error)
}

// Deps are the run's adapters.
type Deps struct {
	Root  Root
	Sleep func(context.Context, time.Duration) error
}

// Host is the run's real adapters.
func Host() Deps { return Deps{Root: &sudo.Sudo{Runner: execx.OS{}}, Sleep: clock.System().Sleep} }

// sessionText is the soak session: provision the daemon as a fresh checkout's person does,
// then start it every ten seconds as a hook would, and keep the session's view of its status.
const sessionText = `#!/bin/bash
set -uo pipefail
cd "$(dirname "$0")/../.."
if ! bash .claude/provision.sh >` + provisionLog + ` 2>&1; then
    echo "provision.sh failed" >>` + provisionLog + `
    exit 1
fi
while :; do
    if ! .claude/hooks-daemon/bin/hooks-daemon start >>untracked/t531/start.log 2>&1; then
        echo "start failed" >>untracked/t531/start.log
    fi
    .claude/hooks-daemon/bin/hooks-daemon status >untracked/t531/status.tmp 2>&1
    mv untracked/t531/status.tmp ` + statusFile + `
    sleep 10
done
`

func seatKey() (paths.SeatKey, paths.TeamID, error) {
	t, err := paths.ParseTeamID(team)
	if err != nil {
		return paths.SeatKey{}, t, fmt.Errorf("%w: team %q: %w", ErrRefused, team, err)
	}
	return paths.LXCSeatKey(t, Checkout, seat), t, nil
}

func unitName() string {
	_, t, err := seatKey()
	if err != nil {
		return ""
	}
	return path.Base(paths.GuestUnitFile(t, Checkout, seat))
}

// soakUnit is the seat's session unit as unit.Render writes it, with only its ExecStart
// replaced by the soak session in the same tmux, so the environment under test is the unit's.
func soakUnit() ([]byte, error) {
	key, t, err := seatKey()
	if err != nil {
		return nil, err
	}
	u, err := paths.ParseGuestUser(Agent)
	if err != nil {
		return nil, fmt.Errorf("%w: user: %w", ErrRefused, err)
	}
	text, err := unit.Render(unit.Session{User: u, Group: Agent, Home: Home, Checkout: Checkout, Team: t, Seat: seat})
	if err != nil {
		return nil, err
	}
	exec := "ExecStart=" + strings.Join([]string{unit.Tmux, "-S", paths.GuestTmuxSocket(key), "new-session", "-d", "-s", team, Checkout + "/" + sessionScript}, " ")
	var out bytes.Buffer
	for line := range strings.Lines(string(text)) {
		if strings.HasPrefix(line, "ExecStart=") {
			line = exec + "\n"
		}
		out.WriteString(line)
	}
	return out.Bytes(), nil
}

func lxcArgv(tool string, args ...string) []string {
	return append([]string{tool, "-n", Container}, args...)
}

func asRoot(argv ...string) []string {
	return append(lxcArgv("lxc-attach", "--clear-env", "--", "/usr/bin/env", "-i", "PATH="+guestPath, "HOME=/root"), argv...)
}

func asAgent(dir string, argv ...string) []string {
	return asRoot(append([]string{"runuser", "-u", Agent, "--", "env", "-i", "-C", dir, "PATH=" + guestPath, "HOME=" + Home}, argv...)...)
}

// maintenance is the seat document's command (docs/agent-bus-lxc-members.md, "Running a
// hooks-daemon command for a seat by hand"), word for word, with the seat's values.
func maintenance(key paths.SeatKey, args ...string) []string {
	return append(lxcArgv("lxc-attach", "--clear-env", "--", "runuser", "-u", Agent, "--",
		"env", "-i", "-C", Checkout, "HOME="+Home, "XDG_RUNTIME_DIR="+paths.GuestRuntimeDir(key),
		"sh", "-c", `set -a && . "$0" && exec .claude/hooks-daemon/bin/hooks-daemon "$@"`,
		paths.GuestSessionEnvFile(key)), args...)
}

func writeFile(as func(...string) []string, file, mode string) []string {
	return as("sh", "-c", `cat >"$0" && chmod `+mode+` "$0"`, file)
}

type runner struct {
	ctx context.Context
	d   Deps
	log io.Writer
}

// run is argv as root, stdin always a pipe of its own (lxc-attach takes ownership of every
// stdio it is handed, so it is never given an inherited one or /dev/null).
func (r runner) run(argv []string, stdin []byte) (string, error) {
	res, err := r.d.Root.CaptureIn(r.ctx, bytes.NewReader(stdin), argv...)
	if err != nil {
		return "", fmt.Errorf("sudo -n %s: %w: %s", strings.Join(argv, " "), err, bytes.TrimSpace(res.Stderr))
	}
	return string(res.Stdout), nil
}

func (r runner) say(format string, a ...any) {
	if _, err := fmt.Fprintf(r.log, "==> "+format+"\n", a...); err != nil {
		return
	}
}

// Run is one soak; its error says which step or sample failed.
func Run(ctx context.Context, d Deps, c Config) (err error) {
	if c.Soak < MinSoak || c.Every <= 0 || c.Ready < c.Every {
		return fmt.Errorf("%w: soak %s (at least %s), every %s, ready within %s", ErrRefused, c.Soak, MinSoak, c.Every, c.Ready)
	}
	r := runner{ctx: ctx, d: d, log: c.Log}
	if err = r.refuseNotOurs(); err != nil {
		return err
	}
	defer func() {
		r.ctx = context.WithoutCancel(ctx)
		if _, derr := r.run(lxcArgv("lxc-destroy", "-f"), nil); derr != nil {
			err = errors.Join(err, derr)
			return
		}
		r.say("destroyed %s", Container)
	}()
	if err = r.create(c); err != nil {
		return err
	}
	key, err := r.prepare(c)
	if err != nil {
		return err
	}
	if err = r.ready(c, key); err != nil {
		return err
	}
	samples, err := r.soak(c, key)
	if err != nil {
		return err
	}
	if err = Judge(samples); err != nil {
		return err
	}
	r.say("PASS: one daemon, PID %d, for %s from the session and from lxc-attach", samples[0].Status.PID, c.Soak)
	return nil
}

// refuseNotOurs refuses a container of the soak's name that is already there, and an agent uid
// a host account has (a privileged container shares the host's uids).
func (r runner) refuseNotOurs() error {
	_, err := r.run([]string{"getent", "passwd", strconv.Itoa(AgentUID)}, nil)
	if ee, ok := errors.AsType[*execx.ExitError](err); !ok || ee.Code != 2 {
		return errors.Join(fmt.Errorf("%w: uid %d must be no host account's (getent exit 2)", ErrRefused, AgentUID), err)
	}
	listed, err := r.run([]string{"lxc-ls", "-1"}, nil)
	if err != nil {
		return err
	}
	for name := range strings.Lines(listed) {
		if strings.TrimSpace(name) == Container {
			return fmt.Errorf("%w: the container %s exists; remove it (sudo lxc-destroy -n %s -f) and run again", ErrRefused, Container, Container)
		}
	}
	return nil
}

func (r runner) create(c Config) error {
	for _, argv := range [][]string{
		lxcArgv("lxc-create", "-t", "download", "--", "--dist", "fedora", "--release", c.Release, "--arch", c.Arch),
		lxcArgv("lxc-start", "-d"),
		lxcArgv("lxc-wait", "-s", "RUNNING", "-t", "30"),
	} {
		if _, err := r.run(argv, nil); err != nil {
			return err
		}
	}
	for range 60 {
		out, err := r.run(lxcArgv("lxc-info", "-iH"), nil)
		if err != nil {
			return err
		}
		for line := range strings.Lines(out) {
			if strings.Count(line, ".") == 3 {
				r.say("%s is running at %s", Container, strings.TrimSpace(line))
				return nil
			}
		}
		if err := r.d.Sleep(r.ctx, time.Second); err != nil {
			return err
		}
	}
	return fmt.Errorf("the container %s has no IPv4 address after 60 s (lxc-net DHCP)", Container)
}

// prepare makes the agent and its checkout, places the session unit and its environment file,
// and starts the unit.
func (r runner) prepare(c Config) (paths.SeatKey, error) {
	key, _, err := seatKey()
	if err != nil {
		return key, err
	}
	text, err := soakUnit()
	if err != nil {
		return key, err
	}
	steps := []step{
		{asRoot("dnf", "-y", "--setopt=install_weak_deps=False", "install", "git-core", "python3", "tmux", "curl", "util-linux-core", "shadow-utils", "procps-ng"), ""},
		{asRoot("useradd", "--uid", strconv.Itoa(AgentUID), "--create-home", Agent), ""},
		{asAgent(Home, "git", "clone", "--depth", "1", c.CloneURL, Checkout), ""},
		{asAgent(Checkout, "mkdir", "-p", path.Dir(sessionScript)), ""},
		{writeFile(func(a ...string) []string { return asAgent(Checkout, a...) }, Checkout+"/"+sessionScript, "0755"), sessionText},
	}
	if err := r.runAll(steps); err != nil {
		return key, err
	}
	if err := r.staleEnvCaught(key); err != nil {
		return key, err
	}
	steps = []step{
		{writeFile(asRoot, "/etc/systemd/system/"+unitName(), "0644"), string(text)},
		{writeFile(asRoot, paths.GuestSessionEnvFile(key), "0644"), "PATH=" + guestPath + "\n"},
		{asRoot("systemctl", "daemon-reload"), ""},
		{asRoot("systemctl", "start", unitName()), ""},
	}
	if err := r.runAll(steps); err != nil {
		return key, err
	}
	r.say("the session unit %s is started as %s (uid %d) in %s", unitName(), Agent, AgentUID, Checkout)
	return key, nil
}

func (r runner) status(argv []string) (Status, error) {
	out, err := r.run(argv, nil)
	if err != nil && !execx.ExitedNonZero(err) {
		return Status{}, err
	}
	return ParseStatus(out)
}

// ready waits for the maintenance command to see the daemon running and the session to have
// written its first status. Until the daemon is provisioned, either may say nothing readable.
func (r runner) ready(c Config, key paths.SeatKey) error {
	var last error
	for range int(c.Ready / c.Every) {
		s, err := r.status(maintenance(key, "status"))
		switch {
		case err != nil && !errors.Is(err, ErrStatus):
			return err
		case err != nil:
			last = err
		case !s.Running:
			last = errors.New("lxc-attach: Daemon: NOT RUNNING")
		default:
			if _, last = r.run(asAgent(Checkout, "test", "-s", statusFile), nil); last == nil {
				r.say("the daemon is up, PID %d", s.PID)
				return nil
			}
		}
		if err := r.d.Sleep(r.ctx, c.Every); err != nil {
			return err
		}
	}
	log, err := r.run(asAgent(Checkout, "cat", provisionLog), nil)
	r.say("provision.log:\n%s", log)
	return errors.Join(fmt.Errorf("%w within %s", ErrNotReady, c.Ready), last, err)
}

// soak samples the daemon from both sides every c.Every for c.Soak.
func (r runner) soak(c Config, key paths.SeatKey) ([]Sample, error) {
	var samples []Sample
	for i := range int(c.Soak/c.Every) + 1 {
		if i > 0 {
			if err := r.d.Sleep(r.ctx, c.Every); err != nil {
				return samples, err
			}
		}
		for _, side := range []struct {
			from string
			argv []string
		}{{FromAttach, maintenance(key, "status")}, {FromSession, asAgent(Checkout, "cat", statusFile)}} {
			s, err := r.status(side.argv)
			if err != nil {
				return samples, fmt.Errorf("sample %d (%s): %w", i, side.from, err)
			}
			samples = append(samples, Sample{From: side.from, Status: s})
			r.say("%s: running %v, PID %d, listeners %d/%d", side.from, s.Running, s.PID, s.Listeners.Bound, s.Listeners.Wired)
		}
	}
	return samples, nil
}

// step is one command of the seat's preparation and its stdin.
type step struct {
	argv  []string
	stdin string
}

func (r runner) runAll(steps []step) error {
	for _, s := range steps {
		if _, err := r.run(s.argv, []byte(s.stdin)); err != nil {
			return err
		}
	}
	return nil
}

// staleEnvCaught seeds the checkout with a stale daemon env file, reads it back from the
// guest, requires the seat check that lxc start and restart run (lxc.CheckDaemonEnv) to refuse
// it, and removes it, so the soak itself runs clean.
func (r runner) staleEnvCaught(key paths.SeatKey) error {
	file := Checkout + "/" + lxc.DaemonEnvFile
	agent := func(a ...string) []string { return asAgent(Checkout, a...) }
	if _, err := r.run(writeFile(agent, file, "0644"), []byte(staleEnv)); err != nil {
		return err
	}
	text, err := r.run(asAgent(Checkout, "cat", file), nil)
	if err != nil {
		return err
	}
	refusal := lxc.CheckDaemonEnv([]byte(text), file, paths.GuestRuntimeDir(key), Checkout)
	if !errors.Is(refusal, guestfacts.ErrRefused) {
		return errors.Join(fmt.Errorf("%w: %s read back as %q", ErrStaleEnvMissed, file, text), refusal)
	}
	r.say("the seat check refuses the seeded %s: %v", lxc.DaemonEnvFile, refusal)
	_, err = r.run(asAgent(Checkout, "rm", "-f", file), nil)
	return err
}
