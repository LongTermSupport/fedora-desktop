package sessions

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// hostSeat writes session's desired membership into the owner's seat store, naming seats, as
// a host `cc --teams` launch leaves it; it is the session's operator-signal.json path.
func (h *harness) hostSeat(session string, seats ...state.DesiredSeat) string {
	h.t.Helper()
	stateHome, err := paths.StateHome(h.env["HOME"], h.env["XDG_STATE_HOME"])
	mustNot(h.t, err)
	store, err := paths.SeatStore(stateHome)
	mustNot(h.t, err)
	name, err := paths.ParseSessionName(session)
	mustNot(h.t, err)
	data, err := state.Desired{Session: name, Seats: append([]state.DesiredSeat{}, seats...), Farewell: []state.Farewell{}, Inbound: state.InboundAccept}.Encode()
	mustNot(h.t, err)
	mustNot(h.t, os.MkdirAll(store.Control(name), 0o700))
	mustNot(h.t, os.WriteFile(store.DesiredFile(name), data, 0o600))
	return store.OperatorSignalFile(name)
}

func mustNot(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Plan 00265 R87: a cc session that is a team seat is reached by teamchat, so it is named as
// told that way and not as not shown; a cc session that is no seat (no desired file, or one
// naming none) is still named not shown.
func TestAHostSeatIsNamedAsReachedByTeamchat(t *testing.T) {
	h := newHarness(t)
	a := h.project("a", true)
	h.okCLI(a)
	alpha, err := paths.ParseTeamID("alpha")
	mustNot(t, err)
	h.hostSeat("cc-a", state.DesiredSeat{Team: alpha, Seat: "1"})
	h.hostSeat("cc-b")
	h.sessions("cc-a 1 "+a, "cc-b 0 "+a, "cc-c 0 "+a)
	h.tmuxOut("list-panes", "")
	h.fake.On([]string{"ps"}, execx.Result{})
	if _, err := h.app.checkProjects(context.Background(), "reboot-warning"); err != nil {
		t.Fatal(err)
	}
	out := h.stderr()
	contains(t, "reached", out, "  told by teamchat: cc-a  in "+a)
	for _, s := range []string{"cc-b", "cc-c"} {
		contains(t, "not shown "+s, out, "  not shown: "+s+"  in "+a)
	}
	if strings.Contains(out, "not shown: cc-a") {
		t.Fatalf("the host seat is named not shown: %q", out)
	}
}

// Plan 00265 R87: notify writes the signal into a host seat's control directory, a fresh id
// each time, and nothing for a cc session that is no seat; a dry run writes nothing.
func TestNotifyWritesTheSignalForAHostSeat(t *testing.T) {
	h := newHarness(t)
	a := h.project("a", true)
	h.okCLI(a)
	alpha, err := paths.ParseTeamID("alpha")
	mustNot(t, err)
	file := h.hostSeat("cc-a", state.DesiredSeat{Team: alpha, Seat: "1"})
	none := h.hostSeat("cc-b")
	h.sessions("cc-a 1 "+a, "cc-b 0 "+a)
	h.tmuxOut("list-panes", "")
	h.fake.On([]string{"ps"}, execx.Result{})
	if _, err := h.app.signalProjects(context.Background(), "reboot-warning", 5, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a dry run wrote the signal: %v", err)
	}
	contains(t, "dry run", h.stderr(), "would tell cc-a reboot-warning (5 min) by teamchat")
	if _, err := h.app.signalProjects(context.Background(), "reboot-warning", 5, false); err != nil {
		t.Fatal(err)
	}
	first := readSignal(t, file)
	if first.Kind != state.SignalRebootWarning || first.Minutes != 5 || first.AtMS != h.clock.UnixMilli() {
		t.Fatalf("signal %+v", first)
	}
	contains(t, "told", h.stderr(), "told cc-a reboot-warning (5 min) by teamchat")
	if _, err := h.app.signalProjects(context.Background(), kindCancelled, 0, false); err != nil {
		t.Fatal(err)
	}
	if second := readSignal(t, file); second.Kind != kindCancelled || second.ID == first.ID {
		t.Fatalf("the withdrawal %+v after %+v", second, first)
	}
	if _, err := os.Stat(none); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a signal was written for a session that is no seat: %v", err)
	}
}

// Plan 00265 R87: a withdrawal reaches a host seat even when a project's check refuses (here
// one with no daemon CLI): the seat needs no project's daemon. A warning then tells no seat.
func TestAWithdrawalReachesAHostSeatPastARefusedProject(t *testing.T) {
	h := newHarness(t)
	a, none := h.project("a", true), h.project("none", false)
	h.okCLI(a)
	alpha, err := paths.ParseTeamID("alpha")
	mustNot(t, err)
	file := h.hostSeat("cc-a", state.DesiredSeat{Team: alpha, Seat: "1"})
	h.sessions("cc-a 1 "+a, "cc-x 0 "+none)
	h.tmuxOut("list-panes", "")
	h.fake.On([]string{"ps"}, execx.Result{})
	if _, err := h.app.signalProjects(context.Background(), "reboot-warning", 5, false); !errors.Is(err, errReported) {
		t.Fatalf("the warning: %v", err)
	}
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused warning told the seat: %v", err)
	}
	if _, err := h.app.signalProjects(context.Background(), kindCancelled, 0, false); !errors.Is(err, errReported) {
		t.Fatalf("the withdrawal: %v", err)
	}
	if s := readSignal(t, file); s.Kind != kindCancelled {
		t.Fatalf("signal %+v", s)
	}
}

func readSignal(t *testing.T, file string) state.OperatorSignal {
	t.Helper()
	data, err := os.ReadFile(file)
	mustNot(t, err)
	s, err := state.DecodeOperatorSignal(data)
	mustNot(t, err)
	return s
}
