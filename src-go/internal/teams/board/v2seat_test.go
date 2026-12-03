package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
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

func seatStoreOf(t *testing.T, h rig) paths.Store {
	t.Helper()
	state, err := paths.StateHome(h.Env["HOME"], "")
	if err != nil {
		t.Fatal(err)
	}
	store, err := paths.SeatStore(state)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// holdIn gives the host seat of the v2 team in the checkout (a letter) the held/ whose held.json
// is record ("" for none).
func holdIn(t *testing.T, h rig, checkout, record string) {
	t.Helper()
	held := filepath.Join(seatStoreOf(t, h).Pool(), strings.Repeat(checkout, 32), teamtest.V2Team, v2Host, "held")
	if err := os.MkdirAll(held, 0o700); err != nil {
		t.Fatal(err)
	}
	if record != "" {
		teamtest.MustWrite(t, filepath.Join(held, "held.json"), record)
	}
}

func heldBy(session string) string {
	return `{"v":1,"session":"` + session + `","claim":"0123456789abcdef","since_ms":1760000000000}`
}

// holdV2Seat gives the host seat of the v2 team a complete holding naming session.
func holdV2Seat(t *testing.T, h rig, session string) {
	t.Helper()
	holdIn(t, h, "a", heldBy(session))
}

// seatLock is the session's seat lock of the v2 team, its directory made.
func seatLock(t *testing.T, h rig, session string) string {
	t.Helper()
	n, err := paths.ParseSessionName(session)
	if err != nil {
		t.Fatal(err)
	}
	id, err := paths.ParseTeamID(teamtest.V2Team)
	if err != nil {
		t.Fatal(err)
	}
	seat := seatStoreOf(t, h).SessionSeat(n, id)
	if err := os.MkdirAll(seat.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	return seat.Lock()
}

// keepSeatLock holds the session's seat lock as its live keeper does, until the test's end.
func keepSeatLock(t *testing.T, h rig, session string) {
	t.Helper()
	f, err := os.OpenFile(seatLock(t, h, session), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		t.Fatal(err)
	}
}

// endedSeatLock is the free seat lock a keeper's end leaves.
func endedSeatLock(t *testing.T, h rig, session string) {
	t.Helper()
	teamtest.MustWrite(t, seatLock(t, h, session), "")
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
	keepSeatLock(t, h, "ccy-held")
	writeSessionRecord(t, h, "ccy-held", "yes")
	row := onlyRowOf(t, collectRows(t, h), v2Host)
	if row.Session != "ccy-held" || row.Record != "ccy-held" || row.Restore != "yes" || !row.HolderRuns {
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

// A holding a run left behind never makes a later session of the same name the holder: its seat
// lock is free, so a live session of that name is not the keeper's, and no line acts on it.
func TestALeftoverHoldingIsNotTakenForALiveSessionOfTheSameName(t *testing.T) {
	h := v2Machine(t, "ccy-held 0 "+teamtest.V2Team+"\n")
	holdV2Seat(t, h, "ccy-held")
	endedSeatLock(t, h, "ccy-held")
	writeSessionRecord(t, h, "ccy-held", "yes")
	row := onlyRowOf(t, collectRows(t, h), v2Host)
	if row.Session != "ccy-held(ended)" || row.Record != "" || row.Restore != "-" || row.HolderRuns {
		t.Fatalf("host row %+v", row)
	}
}

// A holder whose keeper runs but which ccy's tmux does not list is said so, and acted on by no line.
func TestAHolderWhoseKeeperRunsOffCcysTmuxIsNamedAndNotActedOn(t *testing.T) {
	h := v2Machine(t, "")
	holdV2Seat(t, h, "ccy-held")
	keepSeatLock(t, h, "ccy-held")
	row := onlyRowOf(t, collectRows(t, h), v2Host)
	if row.Session != "ccy-held(not on ccy's tmux)" || row.Record != "" || row.HolderRuns {
		t.Fatalf("host row %+v", row)
	}
}

// A holding that cannot be read is not a free seat.
func TestABrokenHoldingIsNotAFreeSeat(t *testing.T) {
	for name, record := range map[string]string{"no record": "", "a record that is not json": "{not json"} {
		h := v2Machine(t, "")
		holdIn(t, h, "a", record)
		row := onlyRowOf(t, collectRows(t, h), v2Host)
		if row.Session != "(holding unreadable)" || row.Record != "" || row.HolderRuns {
			t.Fatalf("%s: host row %+v", name, row)
		}
	}
}

// The same seat held in two checkouts is a conflict, said on the row, never one of them picked.
func TestASeatHeldInTwoCheckoutsIsAConflictOnTheRow(t *testing.T) {
	h := v2Machine(t, "ccy-one 0 "+teamtest.V2Team+"\nccy-two 0 "+teamtest.V2Team+"\n")
	holdIn(t, h, "a", heldBy("ccy-one"))
	holdIn(t, h, "b", heldBy("ccy-two"))
	keepSeatLock(t, h, "ccy-one")
	keepSeatLock(t, h, "ccy-two")
	row := onlyRowOf(t, collectRows(t, h), v2Host)
	if row.Session != "(held in more than one checkout)" || row.Record != "" || row.HolderRuns ||
		!strings.Contains(row.Where, "ccy-one") || !strings.Contains(row.Where, "ccy-two") {
		t.Fatalf("host row %+v", row)
	}
}

// The seat store is located and its checkouts listed once for a pass, so an unreadable store is
// said once however many v2 teams the board has.
func TestAnUnreadableSeatStoreIsSaidOnceForAllV2Teams(t *testing.T) {
	h := v2Machine(t, "")
	h.WriteV2Status(t, "teamtwo", true, teamtest.V2Member("proj.2+desk.lxc", status.KindLXC, false))
	h.On("systemctl is-active teamchat-server@teamtwo.service", "active\n", 0)
	teamtest.MustWrite(t, seatStoreOf(t, h).Pool(), "not a directory")
	collectRows(t, h)
	if n := strings.Count(h.ErrOut.String(), "the seat store could not be read"); n != 1 {
		t.Fatalf("said %d times: %q", n, h.ErrOut.String())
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
