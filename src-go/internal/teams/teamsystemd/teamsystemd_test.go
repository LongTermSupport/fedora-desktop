package teamsystemd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const listPrefix = "systemctl list-units --all --plain --no-legend --type=service agent-bus-hs@*"

func TestHomeserverUnitsParsesListUnits(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "list-units"}, execx.Result{Stdout: []byte(
		"agent-bus-hs@alpha.service loaded active running Agent bus homeserver alpha\n" +
			"\n" +
			"agent-bus-hs@beta.service loaded inactive dead Agent bus homeserver beta\n" +
			"other.service loaded active running Not ours\n")})
	units, err := New(f).HomeserverUnits(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Unit{
		{Name: "agent-bus-hs@alpha.service", Team: "alpha", Load: "loaded", Active: "active", Sub: "running", Description: "Agent bus homeserver alpha"},
		{Name: "agent-bus-hs@beta.service", Team: "beta", Load: "loaded", Active: "inactive", Sub: "dead", Description: "Agent bus homeserver beta"},
	}
	if !slices.Equal(units, want) {
		t.Errorf("got %+v", units)
	}
	if !f.Called(listPrefix) {
		t.Errorf("argv: %v", f.Calls())
	}
}

func TestHomeserverUnitsShortLineKeepsTeam(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl"}, execx.Result{Stdout: []byte("agent-bus-hs@alpha.service\n")})
	units, err := New(f).HomeserverUnits(context.Background())
	if err != nil || len(units) != 1 || units[0].Team != "alpha" {
		t.Fatalf("units %+v err %v", units, err)
	}
}

func TestHomeserverUnitsFailureNamesTheHomeserverUnits(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl"}, execx.Result{ExitCode: 1})
	_, err := New(f).HomeserverUnits(context.Background())
	if err == nil || !strings.Contains(err.Error(), "agent-bus homeserver units") {
		t.Fatalf("got %v", err)
	}
}

func TestHomeserverStateUp(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "is-active", "agent-bus-hs@alpha.service"}, execx.Result{Stdout: []byte("active\n")})
	state, err := New(f).HomeserverState(context.Background(), "alpha")
	if err != nil || state != "up" {
		t.Fatalf("state %q err %v", state, err)
	}
}

func TestHomeserverStateDownNamesSystemdsWord(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "is-active"}, execx.Result{Stdout: []byte("inactive\n"), ExitCode: 3})
	state, err := New(f).HomeserverState(context.Background(), "alpha")
	if err != nil || state != "down (inactive)" {
		t.Fatalf("state %q err %v", state, err)
	}
}

func TestHomeserverStateUnknownWhenSilent(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "is-active"}, execx.Result{ExitCode: 4})
	state, err := New(f).HomeserverState(context.Background(), "alpha")
	if err != nil || state != "down (unknown)" {
		t.Fatalf("state %q err %v", state, err)
	}
}

func TestHomeserverStateCouldNotRun(t *testing.T) {
	if _, err := New(&execx.Fake{}).HomeserverState(context.Background(), "alpha"); !errors.Is(err, execx.ErrUnexpected) {
		t.Fatalf("got %v", err)
	}
}

func launchSpec(t *testing.T) Launch {
	t.Helper()
	return Launch{Team: "alpha", Client: "Element", Desktop: "/home/u/.local/share/applications/agent-bus-alpha-element.desktop", PID: 42, Log: filepath.Join(t.TempDir(), "state", "element-alpha.log")}
}

// sessionProbe is how LaunchClient reads the desktop session's environment (desktopenv.Read).
var sessionProbe = []string{"systemd-run", "--user", "--pipe"}

// session is the user manager's environment the fake answers with.
var session = []string{
	"XDG_RUNTIME_DIR=/run/user/1000", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus", "WAYLAND_DISPLAY=wayland-0",
	"QT_IM_MODULE=ibus", "XMODIFIERS=@im=ibus", "XDG_SESSION_TYPE=wayland",
}

// withSession makes f answer the session probe; registered last, it wins over a systemd-run rule.
func withSession(f *execx.Fake) *execx.Fake {
	f.On(sessionProbe, execx.Result{Stdout: []byte(strings.Join(session, "\x00") + "\x00")})
	return f
}

// launchCall is the client's launch among f's calls (the probe is not it).
func launchCall(t *testing.T, f *execx.Fake) execx.Cmd {
	t.Helper()
	for _, c := range f.Calls() {
		if c.Name == "systemd-run" && len(c.Args) > 1 && c.Args[1] == "--scope" {
			return c
		}
	}
	t.Fatalf("no launch among %v", f.Calls())
	return execx.Cmd{}
}

// Issue #587: the client gets the desktop session's environment alone (the user manager's), never
// that of the process running ccy-teams, which may be an agent's; with no session to read it is
// not started.
func TestLaunchClientStartsWithTheSessionsEnvironmentOnly(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-run"}, execx.Result{})
	withSession(f)
	if err := New(f).LaunchClient(context.Background(), launchSpec(t)); err != nil {
		t.Fatal(err)
	}
	if c := launchCall(t, f); !c.CleanEnv || strings.Join(c.Env, "\n") != strings.Join(session, "\n") {
		t.Errorf("CleanEnv %v, Env %q; want the session's environment alone", c.CleanEnv, c.Env)
	}
	f = &execx.Fake{}
	f.On([]string{"systemd-run"}, execx.Result{})
	f.On(sessionProbe, execx.Result{Stdout: []byte("XDG_RUNTIME_DIR=/r\x00")})
	if err := New(f).LaunchClient(context.Background(), launchSpec(t)); err == nil || !strings.Contains(err.Error(), "no graphical session") {
		t.Fatalf("got %v", err)
	}
	if len(f.Calls()) != 1 {
		t.Errorf("launched with no session: %v", f.Calls())
	}
}

// Plan 00254 Task 6.1: a Lightning team is started the same way, its scope named for Lightning.
func TestLaunchClientNamesItsScopeForTheClient(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-run"}, execx.Result{})
	withSession(f)
	l := Launch{Team: "alpha", Client: "Lightning", Desktop: "/home/u/.local/share/applications/agent-bus-alpha-lightning.desktop", PID: 42, Log: filepath.Join(t.TempDir(), "lightning-alpha.log")}
	if err := New(f).LaunchClient(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	want := "systemd-run --user --scope --quiet --collect --unit ccy-teams-lightning-alpha-42 " +
		"--description Lightning for agent team alpha -- setsid -w gio launch " + l.Desktop
	if got := launchCall(t, f).Line(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	f.On([]string{"systemd-run"}, execx.Result{ExitCode: 1})
	withSession(f)
	if err := New(f).LaunchClient(context.Background(), l); err == nil || !strings.HasPrefix(err.Error(), "Lightning did not start") {
		t.Errorf("the failure names the client: %v", err)
	}
}

func TestLaunchClientArgvAndLog(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-run"}, execx.Result{Stdout: []byte("electron noise\n")})
	withSession(f)
	l := launchSpec(t)
	if err := New(f).LaunchClient(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	want := "systemd-run --user --scope --quiet --collect --unit ccy-teams-element-alpha-42 " +
		"--description Element for agent team alpha -- setsid -w gio launch " + l.Desktop
	c := launchCall(t, f)
	if c.Line() != want {
		t.Errorf("got  %q\nwant %q", c.Line(), want)
	}
	if c.Stdin != nil {
		t.Error("stdin must be empty")
	}
	data, err := os.ReadFile(l.Log)
	if err != nil || string(data) != "electron noise\n" {
		t.Errorf("log %q err %v", data, err)
	}
}

func TestLaunchClientFailureReturnsLogTail(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-run"}, execx.Result{Stdout: []byte("1\n2\n3\n4\n5\n6\n7\n"), ExitCode: 1})
	withSession(f)
	l := launchSpec(t)
	err := New(f).LaunchClient(context.Background(), l)
	var le *LaunchError
	if !errors.As(err, &le) {
		t.Fatalf("got %v", err)
	}
	if le.Log != l.Log || le.Tail != "3\n4\n5\n6\n7" {
		t.Errorf("log %q tail %q", le.Log, le.Tail)
	}
	if !strings.Contains(le.Error(), l.Log) {
		t.Errorf("message %q", le.Error())
	}
}

// logSwapper stands in for a launcher that leaves a directory where the log was.
type logSwapper struct{ log string }

func (s logSwapper) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	if c.Name == "systemd-run" && len(c.Args) > 1 && c.Args[1] == "--pipe" {
		return withSession(&execx.Fake{}).Run(ctx, c)
	}
	if err := os.Remove(s.log); err != nil {
		return execx.Result{}, err
	}
	if err := os.Mkdir(s.log, 0o750); err != nil {
		return execx.Result{}, err
	}
	return execx.Result{}, &execx.ExitError{Code: 1}
}

func TestLaunchClientUnreadableLogSurfacesTheReason(t *testing.T) {
	l := launchSpec(t)
	err := New(logSwapper{log: l.Log}).LaunchClient(context.Background(), l)
	var le *LaunchError
	if !errors.As(err, &le) {
		t.Fatalf("got %v", err)
	}
	if le.Tail != "" || le.TailErr == nil {
		t.Fatalf("tail %q tailErr %v", le.Tail, le.TailErr)
	}
	if !strings.Contains(le.Error(), "could not be read") || !strings.Contains(le.Error(), "directory") {
		t.Errorf("message %q", le.Error())
	}
}

func TestLaunchClientAppendsToExistingLog(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-run"}, execx.Result{Stdout: []byte("new\n")})
	withSession(f)
	l := launchSpec(t)
	if err := os.MkdirAll(filepath.Dir(l.Log), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.Log, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := New(f).LaunchClient(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(l.Log)
	if err != nil || string(data) != "old\nnew\n" {
		t.Errorf("log %q err %v", data, err)
	}
}

func TestLaunchClientCannotCreateLogDir(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l := Launch{Team: "alpha", Desktop: "d", PID: 1, Log: filepath.Join(blocker, "sub", "x.log")}
	f := withSession(&execx.Fake{})
	if err := New(f).LaunchClient(context.Background(), l); err == nil || !strings.Contains(err.Error(), "log directory") {
		t.Fatalf("got %v", err)
	}
}

func TestLaunchClientCouldNotStartSystemdRun(t *testing.T) {
	err := New(withSession(&execx.Fake{})).LaunchClient(context.Background(), launchSpec(t))
	var le *LaunchError
	if !errors.As(err, &le) || !errors.Is(err, execx.ErrUnexpected) {
		t.Fatalf("got %v", err)
	}
}
