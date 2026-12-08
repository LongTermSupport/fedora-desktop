// Package teamtest is the fake machine the ccy-teams packages are tested against: a Host over
// an execx.Fake and buffers, with helpers to script what the tools answer and to count what was
// started. Tests of the table, the picker and the app all build on it, so the machine they
// describe is the same one.
package teamtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostcheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/playlock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/config"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// What the scripted tools answer for team alpha.
const (
	BusList = "HUMAN\towner\tjoin\n" +
		"HUMAN\tguest\tinvite\n" +
		"HUMAN\tghost\t-\n" +
		"MEMBER\tproj.1+local.podman\tdev\tjoin\tactive\n" +
		"LIVE\tproj.1+local.podman\tlistening\n" +
		"MEMBER\tproj.2+local.podman\tdev\tjoin\tparked\n" +
		"LIVE\tproj.2+local.podman\tstale\n" +
		BoxMember
	// BoxMember is the LXC member's MEMBER and LIVE lines of BusList, which a test removes whole.
	BoxMember = "MEMBER\tproj.box+role.lxc\tops\tjoin\tactive\nLIVE\tproj.box+role.lxc\t-\n"
	// HostVarsAlpha is a host_vars declaring team alpha present on port 6167 at the bus address
	// 192.0.2.10, with no description: declared, it reads as alpha.agent-bus.internal at
	// http://192.0.2.10:6167.
	HostVarsAlpha = "agent_bus_address: 192.0.2.10\nagent_bus_teams:\n  - team: alpha\n    port: 6167\n"
	UnitAlpha     = "agent-bus-hs@alpha.service loaded active running Homeserver alpha\n"
	// LxcPath is where root's LXC keeps its containers (hostcheckout's default); LxcContainer is
	// one of them.
	LxcPath      = hostcheckout.DefaultLxcPath
	LxcContainer = "box"
	// SudoBus is the start of every agent-bus call made as root.
	SudoBus = "sudo -n /usr/local/bin/agent-bus "
)

// World is a Host on a fake machine. Fake answers the commands, Out and ErrOut are the
// streams, Env is the environment, Root the checkout.
type World struct {
	Host   *host.Host
	Out    *bytes.Buffer
	ErrOut *bytes.Buffer
	Fake   *execx.Fake
	Env    map[string]string
	Root   string

	counted int

	seatMu    sync.Mutex
	seatLocks map[string]*os.File
}

// New is a Host over a scratch root with an installed ccy lib and the declare helper present,
// so the flows get past their start-up checks. Nothing is scripted yet.
func New(t *testing.T) *World {
	t.Helper()
	root := t.TempDir()
	lib := filepath.Join(root, "lib")
	MustWrite(t, filepath.Join(lib, "tmux-session.bash"), "")
	MustWrite(t, filepath.Join(root, "helpers", "agent_bus", "declare.py"), "")
	w := &World{
		Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}, Fake: &execx.Fake{}, Root: root,
	}
	// The runtime directory the play lock is taken in: the user's own, which only it can write.
	run := filepath.Join(root, "run")
	if err := os.Mkdir(run, 0o700); err != nil {
		t.Fatal(err)
	}
	w.Env = map[string]string{"CCY_LIB": lib, "HOME": filepath.Join(root, "home"), "XDG_RUNTIME_DIR": run}
	getenv := func(k string) string { return w.Env[k] }
	w.Host = &host.Host{
		Config: config.Load(root, getenv),
		Runner: w.Fake, Stdout: w.Out, Stderr: w.ErrOut, Getenv: getenv, Stdin: &bytes.Buffer{},
		InContainer: func() bool { return false },
		// The test's HOME stands in for the passwd database, so no test reaches the real home.
		UserHome: func(int) (string, error) { return w.Env["HOME"], nil },
	}
	w.Host.AppliedDir = filepath.Join(root, "applied")
	// The v2 records are read under the world's own root, never the machine's.
	w.Host.TeamchatRoot = filepath.Join(root, "teamchat")
	w.Host.Wire()
	// A run that made sudo ready ends by dropping the credential.
	w.On("sudo -k", "", 0)
	w.keepSession(SessionProbe)
	// Root's LXC configuration, read before a checkout is offered for a session: absent, so
	// LXC keeps its containers in the default LxcPath.
	w.Host.Checkouts.ReadFile = func(string) ([]byte, error) { return nil, fs.ErrNotExist }
	registerReadCheck(t, w.Fake)
	return w
}

// InLxcCheckout makes the working directory a checkout inside LXC container LxcContainer's root
// filesystem, seen from the host; it returns that checkout's top.
func (w *World) InLxcCheckout() string {
	top := LxcPath + "/" + LxcContainer + "/rootfs/srv/proj"
	w.On("git rev-parse --is-inside-work-tree", "true\n", 0)
	w.On("git rev-parse --show-toplevel", top+"\n", 0)
	return top
}

// Populated is New with team alpha declared, built and up, one checkout with a held seat, and a
// sudoers rule that lets the roster be read.
func Populated(t *testing.T) *World {
	t.Helper()
	w := New(t)
	w.AddSeat(t, w.Checkout(), "alpha", "1", "proj.1+local.podman")
	w.AddSeat(t, w.Checkout(), "alpha", "dev", "proj.dev+local.podman")
	w.HoldSeat(t, w.Checkout(), "alpha", "1", true)
	w.WriteHostVars(t, HostVarsAlpha)
	w.OnDeclare("status", "STATUS\talpha\tcurrent\t-\n")
	w.On("systemctl list-units", UnitAlpha, 0)
	w.On("systemctl is-active agent-bus-hs@alpha.service", "active\n", 0)
	w.On("tmux -L ccy list-sessions", "ccy-proj 0 "+w.Checkout()+"\n", 0)
	w.OnNotARepository()
	w.On(SudoBus+"list alpha", BusList, 0)
	w.On(SudoBus+"human devices alpha owner", "", 0)
	w.On(SudoBus+"human devices alpha guest", "DEVICE\ta\t-\nDEVICE\tb\t1\n", 0)
	w.On(SudoBus+"human devices alpha ghost", "DEVICE\ta\t-\n", 0)
	MustWrite(t, filepath.Join(w.Root, "home/.local/state/ccy/sessions/ccy-proj"),
		"ccy-session-record 1\nname=ccy-proj\ndir="+w.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\narg=--teams\narg=1@alpha\n")
	// The root health check's record (helpers/agent_bus/health.py): no problem, current until 2100.
	MustWrite(t, filepath.Join(w.Host.AppliedDir, "health", "alpha.json"),
		`{"checked": 1791000000, "expires": 4102444800, "problems": []}`)
	return w
}

// Checkout is the project checkout Populated sets up.
func (w *World) Checkout() string { return filepath.Join(w.Root, "proj") }

// On scripts every command whose argv starts with prefix (space-separated).
func (w *World) On(prefix, stdout string, code int) {
	w.Fake.On(scriptable(prefix), execx.Result{Stdout: []byte(stdout), ExitCode: code})
	w.keepSession(prefix)
}

// OnErr is On with a stderr text, for commands that fail with a reason.
func (w *World) OnErr(prefix, stderr string, code int) {
	w.Fake.On(scriptable(prefix), execx.Result{Stderr: []byte(stderr), ExitCode: code})
	w.keepSession(prefix)
}

// ClientLaunch is the start of a client's launch (teamsystemd.LaunchClient), which the
// session's environment is read before (SessionProbe).
const ClientLaunch = "systemd-run --user --scope"

// SessionProbe is how a client launch reads the desktop session's environment (desktopenv.Read).
const SessionProbe = "systemd-run --user --pipe"

// Session is the desktop session's environment the world's user manager answers with.
var Session = []string{
	"XDG_RUNTIME_DIR=/run/user/1000", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus",
	"WAYLAND_DISPLAY=wayland-0", "QT_IM_MODULE=ibus", "XMODIFIERS=@im=ibus", "XDG_SESSION_TYPE=wayland",
}

// keepSession answers the session probe again after a rule for prefix that would shadow it.
func (w *World) keepSession(prefix string) {
	if strings.HasPrefix(SessionProbe, prefix) {
		w.Fake.On(strings.Fields(SessionProbe), execx.Result{Stdout: []byte(strings.Join(Session, "\x00") + "\x00")})
	}
}

// scriptable is prefix's argv; a read ccy-teams answers in-process panics, since no process
// answers it and scripting one would prove nothing.
func scriptable(prefix string) []string {
	argv := strings.Fields(prefix)
	if why := inProcessRead(argv); why != "" {
		panic("teamtest: " + why)
	}
	return argv
}

// inProcessRead says why argv is a read ccy-teams answers in-process, or is "" for any other
// command: the seat list (a failing read is a seat on disk: BreakSeat, CrashSeat) and the
// declare.py reads (a host_vars file: WriteHostVars).
func inProcessRead(argv []string) string {
	if len(argv) >= 3 && argv[0] == "agent-bus" && argv[1] == "seat" && argv[2] == "list" {
		return "agent-bus seat list is read in-process; make the seat on disk (AddSeat, BreakSeat, CrashSeat)"
	}
	i := slices.Index(argv, "helpers.agent_bus.declare")
	if len(argv) > 0 && argv[0] == "env" && i > 0 && i+1 < len(argv) && slices.Contains(declareReads, argv[i+1]) {
		return "declare " + argv[i+1] + " is read in-process; write the host_vars with WriteHostVars"
	}
	return ""
}

// errorer is the part of testing.T refuseInProcessReads reports through.
type errorer interface {
	Helper()
	Errorf(format string, args ...any)
}

// cleanuper is the part of testing.T refuseOnCleanup registers with.
type cleanuper interface {
	errorer
	Cleanup(fn func())
}

// refuseOnCleanup makes t, when it ends, fail if fake ran a read ccy-teams answers in-process.
func refuseOnCleanup(t cleanuper, fake *execx.Fake) {
	t.Cleanup(func() { refuseInProcessReads(t, fake) })
}

// registerReadCheck is what New registers its Fake with: refuseOnCleanup, a variable so a test
// can see New register it.
var registerReadCheck = refuseOnCleanup

// refuseInProcessReads fails t if any command fake ran is a read ccy-teams answers in-process.
// It catches a rule set on the Fake directly, past scriptable.
func refuseInProcessReads(t errorer, fake *execx.Fake) {
	t.Helper()
	for _, c := range fake.Calls() {
		if why := inProcessRead(append([]string{c.Name}, c.Args...)); why != "" {
			t.Errorf("teamtest: %s ran as a process: %s", c.Line(), why)
		}
	}
}

// NotARepository is git's own refusal for a folder in no repository, the one refusal
// gitx.ProjectHere reads as "not a checkout".
const NotARepository = "fatal: not a git repository (or any of the parent directories): .git"

// OnNotARepository scripts git to say the folder is in no repository.
func (w *World) OnNotARepository() {
	w.OnErr("git rev-parse --is-inside-work-tree", NotARepository, 128)
}

// DeclarePrefix is the argv start of one declare.py subcommand.
func (w *World) DeclarePrefix(sub string) string {
	return "env PYTHONPATH=" + w.Host.RootDir + " /usr/bin/python3 -P -m helpers.agent_bus.declare " + sub
}

// declareReads are the declare.py subcommands ccy-teams answers in-process from the host_vars
// file: a test gives them a file (WriteHostVars), never a script.
var declareReads = []string{
	"declared", "overview", "limited", "undescribed", "element-teams", "teams-for", "choices",
	"github-remote", "address", "settings", "next-steps", "lxc-members",
}

// OnDeclare scripts one declare.py subcommand that still runs Python: status, an edit or a
// check. A read panics (scriptable).
func (w *World) OnDeclare(sub, stdout string) {
	w.On(w.DeclarePrefix(sub), stdout, 0)
}

// WriteHostVars makes text the host_vars file the reads answer from.
func (w *World) WriteHostVars(t *testing.T, text string) {
	t.Helper()
	MustWrite(t, w.Host.HostVars, text)
}

// OnDeclareEdit scripts an edit of declare.py (an editing subcommand, still Python) that
// prints stdout and leaves the host_vars as after, as the real edit writes it, so the reads
// that follow it answer from the edited file.
func (w *World) OnDeclareEdit(sub, stdout, after string) {
	w.Fake.OnFunc(scriptable(w.DeclarePrefix(sub)), func(execx.Cmd) (execx.Result, error) {
		if err := os.WriteFile(w.Host.HostVars, []byte(after), 0o600); err != nil {
			return execx.Result{}, err
		}
		return execx.Result{Stdout: []byte(stdout)}, nil
	})
}

// HostVarsWithLxc is HostVarsAlpha with these agent_bus_lxc_members entries, each written as
// the entry the reader answers it from: an empty Host, Role, State, Checkout or Seat, and a false
// Service, are left out.
func HostVarsWithLxc(members ...declare.LxcMember) string {
	var text strings.Builder
	text.WriteString(HostVarsAlpha)
	if len(members) > 0 {
		text.WriteString("agent_bus_lxc_members:\n")
	}
	for _, m := range members {
		fmt.Fprintf(&text, "  - team: %s\n    container: %s\n    user: %s\n", m.Team, m.Container, m.User)
		for _, kv := range [][2]string{{"host", m.Host}, {"role", m.Role}, {"state", m.State}, {"checkout", m.Checkout}, {"seat", m.Seat}} {
			if kv[1] != "" {
				fmt.Fprintf(&text, "    %s: %s\n", kv[0], kv[1])
			}
		}
		if m.Service {
			text.WriteString("    service: true\n")
		}
	}
	return text.String()
}

// WriteHostVarsIfAbsent is WriteHostVars when the world has no host_vars file yet.
func (w *World) WriteHostVarsIfAbsent(t *testing.T, text string) {
	t.Helper()
	if _, err := os.Stat(w.Host.HostVars); errors.Is(err, fs.ErrNotExist) {
		w.WriteHostVars(t, text)
	} else if err != nil {
		t.Fatal(err)
	}
}

// Spawned counts the processes the fake runner was asked to start since the last call, by
// program and subcommand.
func (w *World) Spawned() map[string]int {
	counts := map[string]int{}
	calls := w.Fake.Calls()
	for _, c := range calls[w.counted:] {
		key := c.Name
		switch {
		case c.Name == "env" && len(c.Args) > 5 && strings.HasPrefix(c.Args[0], "PYTHONPATH="):
			key = "declare.py " + c.Args[5]
		case c.Name == "sudo" && len(c.Args) > 3 && c.Args[2] == "human":
			key = "agent-bus human " + c.Args[3]
		case c.Name == "sudo" && len(c.Args) > 2:
			key = "agent-bus " + c.Args[2]
		case c.Name == "agent-bus" && len(c.Args) > 1:
			key = "agent-bus (user) " + c.Args[0] + " " + c.Args[1]
		}
		counts[key]++
	}
	w.counted = len(calls)
	return counts
}

// HoldPlayNote is the holder line HoldPlayLock writes: another play run, a meta-deploy unit.
const HoldPlayNote = "pid=999 what=run.bash playbooks/imports/play-basic-configs.yml since=2026-10-16T11:59:20Z\n"

// HoldPlayLock takes the play lock in the world's runtime directory on a descriptor of its own,
// as another play run does, until the test ends or the returned func lets it go.
func (w *World) HoldPlayLock(t *testing.T) func() {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(w.Env["XDG_RUNTIME_DIR"], playlock.Name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte(HoldPlayNote), 0); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			if err := f.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(release)
	return release
}

// SeatDir is the folder of seat of team in checkout.
func SeatDir(checkout, team, seat string) string {
	return filepath.Join(checkout, ".claude/ccy/pingbus/seats", team, seat)
}

// AddSeat makes seat of team in checkout as a seat take leaves it, read by the in-process seat
// reader: a member.json naming handle on the team's server. It is free until HoldSeat holds it.
func (w *World) AddSeat(t *testing.T, checkout, team, seat, handle string) {
	t.Helper()
	MustWrite(t, filepath.Join(SeatDir(checkout, team, seat), "member.json"), memberJSON(team, handle, "http://192.0.2.10:6167"))
}

// memberJSON is the member.json a seat take writes for handle on team's server at baseURL.
func memberJSON(team, handle, baseURL string) string {
	server := team + ".agent-bus.internal"
	return `{"protocol": 1, "team": "` + team + `", "user_id": "@` + handle + `:` + server + `", "server_name": "` + server +
		`", "base_url": "` + baseURL + `", "plain_http_hosts": ["192.0.2.10"], "token_file": "token", "admin": "@admin:` + server +
		`", "room": "!` + strings.Repeat("A", 43) + `"}`
}

// RemoveSeat lets go of seat's lock and removes its folder, as a seat retire does.
func (w *World) RemoveSeat(t *testing.T, checkout, team, seat string) {
	t.Helper()
	w.HoldSeat(t, checkout, team, seat, false)
	if err := os.RemoveAll(SeatDir(checkout, team, seat)); err != nil {
		t.Fatal(err)
	}
}

// BreakSeat makes seat's member.json one the reader refuses, so the seat is left out and named.
func (w *World) BreakSeat(t *testing.T, checkout, team, seat string) {
	t.Helper()
	MustWrite(t, filepath.Join(SeatDir(checkout, team, seat), "member.json"), "{}")
}

// CrashSeat makes seat's member.json one v1's seat list crashed on (a base_url python's urlsplit
// raises on), so the whole list cannot be read: the in-process reader's failure.
func (w *World) CrashSeat(t *testing.T, checkout, team, seat string) {
	t.Helper()
	MustWrite(t, filepath.Join(SeatDir(checkout, team, seat), "member.json"),
		memberJSON(team, "proj."+seat+"+local.podman", "http://[2001:db8::1"))
}

// HoldSeat takes seat's seat.lock on a descriptor of its own, as the session sitting in it
// does, until the test ends; held false lets it go. Asking for the state it is in does nothing.
func (w *World) HoldSeat(t *testing.T, checkout, team, seat string, held bool) {
	t.Helper()
	path := filepath.Join(SeatDir(checkout, team, seat), "seat.lock")
	w.seatMu.Lock()
	defer w.seatMu.Unlock()
	if w.seatLocks == nil {
		w.seatLocks = map[string]*os.File{}
	}
	f, holding := w.seatLocks[path]
	switch {
	case held == holding:
		return
	case !held:
		delete(w.seatLocks, path)
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	w.seatLocks[path] = f
	t.Cleanup(func() { w.HoldSeat(t, checkout, team, seat, false) })
}

// PlayLockHeld is whether anyone holds the play lock in the world's runtime directory now.
func (w *World) PlayLockHeld(t *testing.T) bool {
	t.Helper()
	probe := playlock.New(func(k string) string { return w.Env[k] })
	lock, err := probe.Take(context.Background(), "probe", 0, nil)
	if errors.As(err, new(*playlock.TimeoutError)) {
		return true
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	return false
}

// MustWrite writes a file, making its directories.
func MustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
