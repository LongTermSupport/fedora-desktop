package systemd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

func TestRebootRunsSystemctlRebootStreamingToTheGivenWriter(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "reboot"}, execx.Result{})
	var sink strings.Builder
	if err := (&Systemd{Runner: f}).Reboot(context.Background(), &sink); err != nil {
		t.Fatal(err)
	}
	calls := f.Calls()
	if len(calls) != 1 || calls[0].Line() != "systemctl reboot" || calls[0].Stdout != &sink || calls[0].Stderr != &sink {
		t.Fatalf("calls %v", calls)
	}
}

func TestRebootReturnsTheRunnersErrorUnwrappedForItsExitCode(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "reboot"}, execx.Result{ExitCode: 4})
	err := (&Systemd{Runner: f}).Reboot(context.Background(), &strings.Builder{})
	if exit, ok := errors.AsType[*execx.ExitError](err); !ok || exit.Code != 4 {
		t.Fatalf("got %v", err)
	}
}

func TestCanRebootAsksLogindAndReturnsItsReplyAndError(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{
		"busctl", "--system", "call", "org.freedesktop.login1", "/org/freedesktop/login1",
		"org.freedesktop.login1.Manager", "CanReboot",
	}, execx.Result{Stdout: []byte("s \"yes\"\n")})
	out, err := (&Systemd{Runner: f}).CanReboot(context.Background())
	if err != nil || out != "s \"yes\"\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestCanRebootReturnsTheRefusalWithItsText(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"busctl"}, execx.Result{ExitCode: 1, Stderr: []byte("no bus")})
	out, err := (&Systemd{Runner: f}).CanReboot(context.Background())
	if err == nil || !strings.Contains(out, "no bus") {
		t.Fatalf("got %q, %v", out, err)
	}
}

const listLine = "systemctl list-units --all --plain --no-legend --type=service demo@*"

func TestListServicesParsesListUnits(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "list-units"}, execx.Result{Stdout: []byte(
		"demo@alpha.service loaded active running Demo alpha\n" +
			"\n" +
			"demo@beta.service loaded inactive dead Demo beta\n")})
	lines, err := (&Systemd{Runner: f}).ListServices(context.Background(), "demo@*")
	if err != nil {
		t.Fatal(err)
	}
	want := []ServiceLine{
		{Name: "demo@alpha.service", Load: "loaded", Active: "active", Sub: "running", Description: "Demo alpha"},
		{Name: "demo@beta.service", Load: "loaded", Active: "inactive", Sub: "dead", Description: "Demo beta"},
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got %+v", lines)
	}
	if !f.Called(listLine) {
		t.Errorf("argv: %v", f.Calls())
	}
}

func TestListServicesKeepsAShortLine(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl"}, execx.Result{Stdout: []byte("demo@alpha.service\n")})
	lines, err := (&Systemd{Runner: f}).ListServices(context.Background(), "demo@*")
	if err != nil || len(lines) != 1 || lines[0].Name != "demo@alpha.service" || lines[0].Active != "" {
		t.Fatalf("lines %+v err %v", lines, err)
	}
}

func TestListServicesFailureIsSystemctlsOwn(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl"}, execx.Result{ExitCode: 1})
	_, err := (&Systemd{Runner: f}).ListServices(context.Background(), "demo@*")
	if err == nil || !strings.Contains(err.Error(), "systemctl exited 1") {
		t.Fatalf("got %v", err)
	}
}

// Any unit's state is asked the same way: a unit is named whole.
func TestUnitStateNamesAnyUnitsState(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "is-active", "teamchat-server@ops.service"}, execx.Result{Stdout: []byte("failed\n"), ExitCode: 3})
	state, err := (&Systemd{Runner: f}).UnitState(context.Background(), "teamchat-server@ops.service")
	if err != nil || state != "down (failed)" {
		t.Fatalf("state %q err %v", state, err)
	}
}

func TestUnitStateUpAndUnknown(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "is-active", "a.service"}, execx.Result{Stdout: []byte("active\n")})
	f.On([]string{"systemctl", "is-active", "b.service"}, execx.Result{ExitCode: 4})
	s := &Systemd{Runner: f}
	if state, err := s.UnitState(context.Background(), "a.service"); err != nil || state != HomeserverUp {
		t.Errorf("active: %q %v", state, err)
	}
	if state, err := s.UnitState(context.Background(), "b.service"); err != nil || state != "down (unknown)" {
		t.Errorf("silent: %q %v", state, err)
	}
	if _, err := (&Systemd{Runner: &execx.Fake{}}).UnitState(context.Background(), "c.service"); !errors.Is(err, execx.ErrUnexpected) {
		t.Errorf("could not run: %v", err)
	}
}

func TestStateWordIsTheAnswerForAnActiveColumn(t *testing.T) {
	for active, want := range map[string]string{
		"active": "up", "inactive": "down (inactive)", "failed": "down (failed)", "activating": "down (activating)", "": "down (unknown)",
	} {
		if got := StateWord(active); got != want {
			t.Errorf("StateWord(%q) = %q, want %q", active, got, want)
		}
	}
}
