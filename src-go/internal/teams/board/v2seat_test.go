package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// Plan 00282 Task 2.4: a v2 seat's row says which ccy session holds the seat (the seat store's
// holding, the one record of it) and whether that session's record restores it after a reboot.

// v2Machine is a machine whose only team is the v2 team, its tmux listing live.
func v2Machine(t *testing.T, tmux string) rig {
	t.Helper()
	h := newRig(t)
	h.WriteHostVars(t, "agent_bus_address: 192.0.2.10\n")
	h.On("systemctl list-units", "", 0)
	h.OnDeclare("status", "")
	h.On("tmux -L ccy list-sessions", tmux, 0)
	h.OnNotARepository()
	withV2Team(t, h)
	return h
}

// holdV2Seat gives the host seat of the v2 team a complete holding naming session.
func holdV2Seat(t *testing.T, h rig, session string) {
	t.Helper()
	state, err := paths.StateHome(h.Env["HOME"], "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(state)
	if err != nil {
		t.Fatal(err)
	}
	held := filepath.Join(store.Pool(), strings.Repeat("a", 32), teamtest.V2Team, v2Host, "held")
	if err := os.MkdirAll(held, 0o700); err != nil {
		t.Fatal(err)
	}
	record := `{"v":1,"session":"` + session + `","claim":"0123456789abcdef","since_ms":1760000000000}`
	teamtest.MustWrite(t, filepath.Join(held, "held.json"), record)
}

func writeSessionRecord(t *testing.T, h rig, name, restore string) {
	t.Helper()
	teamtest.MustWrite(t, filepath.Join(h.Root, "home/.local/state/ccy/sessions", name),
		"ccy-session-record 1\nname="+name+"\ndir="+h.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore="+restore+"\narg=--teams\narg=9@"+teamtest.V2Team+"\n")
}

// A host seat held by a live session shows the session and its record's restore; the session is
// the row's Record, which the menu's Attach, restore and Remove act on.
func TestAV2SeatRowShowsTheSessionHoldingItAndItsRestore(t *testing.T) {
	h := v2Machine(t, "ccy-held 0 "+teamtest.V2Team+"\n")
	holdV2Seat(t, h, "ccy-held")
	writeSessionRecord(t, h, "ccy-held", "yes")
	row := onlyRowOf(t, collectRows(t, h), v2Host)
	if row.Session != "ccy-held" || row.Record != "ccy-held" || row.Restore != "yes" {
		t.Fatalf("host row %+v\n%s", row, h.ErrOut.String())
	}
	if row.Dir != "-" || !row.V2 {
		t.Fatalf("host row %+v", row)
	}
}

// A holder that is not running says so, and a record that turns restore off says no.
func TestAV2SeatRowOfAStoppedSessionSaysStoppedAndRestoreNo(t *testing.T) {
	h := v2Machine(t, "")
	holdV2Seat(t, h, "ccy-gone")
	writeSessionRecord(t, h, "ccy-gone", "no")
	row := onlyRowOf(t, collectRows(t, h), v2Host)
	if row.Session != "ccy-gone(stopped)" || row.Record != "ccy-gone" || row.Restore != "no" {
		t.Fatalf("host row %+v", row)
	}
}

// A seat nothing holds, and a holder with no record, show "-" where nothing is known; an LXC seat
// has no ccy session on this machine's tmux, so it shows "-" too.
func TestAV2SeatRowWithNoHolderOrRecordShowsDashes(t *testing.T) {
	h := v2Machine(t, "")
	rows := collectRows(t, h)
	for _, handle := range []string{v2Host, v2Box} {
		if row := onlyRowOf(t, rows, handle); row.Session != "-" || row.Record != "" || row.Restore != "-" {
			t.Fatalf("%s row %+v", handle, row)
		}
	}
	holdV2Seat(t, h, "ccy-norecord")
	if row := onlyRowOf(t, collectRows(t, h), v2Host); row.Session != "ccy-norecord(stopped)" || row.Restore != "-" {
		t.Fatalf("host row %+v", row)
	}
}

// A seat store that cannot be read is said, never taken for "no holder".
func TestAnUnreadableSeatStoreIsSaidOnTheBoard(t *testing.T) {
	h := v2Machine(t, "")
	state, err := paths.StateHome(h.Env["HOME"], "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(state)
	if err != nil {
		t.Fatal(err)
	}
	teamtest.MustWrite(t, store.Pool(), "not a directory")
	rows := collectRows(t, h)
	if row := onlyRowOf(t, rows, v2Host); row.Session != "-" {
		t.Fatalf("host row %+v", row)
	}
	if !strings.Contains(h.ErrOut.String(), "seat store") {
		t.Fatalf("nothing said of the seat store: %q", h.ErrOut.String())
	}
}
