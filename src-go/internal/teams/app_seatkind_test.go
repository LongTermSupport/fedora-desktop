package teams

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamchatlaunch"
)

// The wired hot control opens a cc session's seats as host seats and a ccy session's as podman
// seats (session add and remove on a running session).
func TestTheWiredHotControlOpensACCSessionsHostSeats(t *testing.T) {
	h := newHarness(t)
	name, err := paths.ParseSessionName("s1")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(h.Checkout(), 0o750); err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(filepath.Join(h.Env["HOME"], ".local", "state"))
	if err != nil {
		t.Fatal(err)
	}
	d := state.Desired{Session: name, Generation: 1, Seats: []state.DesiredSeat{}, Farewell: []state.Farewell{}, Inbound: state.InboundAccept}
	if err = teamchatlaunch.WriteDesired(store, d); err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]string{membership.KindCC: "host", membership.KindCcy: "podman"} {
		seats, found, err := h.app.Session.Teamchat(h.Checkout(), "s1", kind)
		if err != nil || !found {
			t.Fatalf("%s: found %v, err %v", kind, found, err)
		}
		hot, ok := seats.(*teamchatlaunch.HotSeats)
		if !ok {
			t.Fatalf("a %s session's seats are %T, want *HotSeats", kind, seats)
		}
		if got := hot.Kind(); got != want {
			t.Fatalf("a %s session's seats are %q seats, want %q", kind, got, want)
		}
	}
}
