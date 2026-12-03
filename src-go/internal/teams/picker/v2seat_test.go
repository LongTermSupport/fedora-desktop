package picker

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// Plan 00282 Task 2.4: a v2 host seat's row offers Attach, restore on or off, and Remove and Park
// of its seat, all through the session that holds it (the seat store's holder, the row's Record).

const v2Held = "ccy-held"

// v2SeatRow is a v2 host member's row held by session v2Held, as the board builds it.
func v2SeatRow(record, restore string) board.Row {
	return board.Row{
		Team: teamtest.V2Team, Member: "proj.9+local.podman", Kind: board.KindCcy, Handle: "proj.9+local.podman",
		Dir: "-", Session: record, Record: record, Restore: restore, V2: true, State: "enrolled",
	}
}

const (
	attachLine = "Attach this terminal to the seat's session"
	restoreOff = "Stop starting its session again after a reboot"
	restoreOn  = "Start its session again after a reboot"
	removeLine = "Remove its seat from " + teamtest.V2Team
	parkLine   = "Remove its seat from " + teamtest.V2Team + " and park its member"
)

// running is row with its holder's keeper running: the board's HolderRuns.
func running(row board.Row) board.Row {
	row.HolderRuns = true
	return row
}

// A seat held by a running session offers its attach, its restore, then help, and last its two
// removals, which are destructive.
func TestAV2SeatRowHeldByARunningSessionOffersAttachRestoreAndRemove(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	r.snap.Live[v2Held] = 0
	r.snap.SessionRestore[v2Held] = true
	want := []string{attachLine, restoreOff, helpLabel, removeLine, parkLine}
	if got := h.labels(r, running(v2SeatRow(v2Held, "yes"))); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	r.snap.SessionRestore[v2Held] = false
	want[1] = restoreOn
	if got := h.labels(r, running(v2SeatRow(v2Held, "no"))); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
}

// A seat nothing holds has nothing to attach or remove: help alone.
func TestAV2SeatRowWithNoHolderOffersHelpAlone(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	if got := h.labels(r, v2SeatRow("", "-")); !slices.Equal(got, []string{helpLabel}) {
		t.Fatalf("menu %q", got)
	}
}

// A holder that is not running keeps its lines, each saying why it cannot act, and a record with
// no restore word offers no restore line.
func TestAV2SeatRowOfAStoppedSessionSaysWhyItCannotAct(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	why := ": unavailable, it is not running in ccy's tmux"
	want := []string{attachLine + why, helpLabel, removeLine + why, parkLine + why}
	if got := h.labels(r, v2SeatRow(v2Held, "-")); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
}

// Remove and Park run `session remove` on the holding session, the park with --park; the command
// asks its own question.
func TestRemovingAV2SeatRowRunsSessionRemoveOnItsHolder(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	r.snap.Live[v2Held] = 0
	row := running(v2SeatRow(v2Held, "yes"))
	for _, id := range []string{actRemove, actPark} {
		if _, err := r.do(context.Background(), id, row); err != nil {
			t.Fatal(err)
		}
	}
	h.wantRuns(t, []string{"remove", v2Held, teamtest.V2Team}, []string{"remove", v2Held, teamtest.V2Team, "--park"})
}

// A removal of a seat whose session is not running is refused by name, and runs nothing.
func TestRemovingAV2SeatRowOfAStoppedSessionIsRefused(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	if _, err := r.do(context.Background(), actPark, v2SeatRow(v2Held, "yes")); err != nil {
		t.Fatal(err)
	}
	h.wantRuns(t)
	h.wantErr(t, "ccy-held is not running in ccy's tmux")
}

// Attach on a v2 seat row attaches the holding session, never a checkout's seat; a holder that
// does not run is refused by name.
func TestAttachingAV2SeatRowRefusesAStoppedHolderByName(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	if _, err := r.do(context.Background(), actAttach, v2SeatRow(v2Held, "yes")); err != nil {
		t.Fatal(err)
	}
	h.wantErr(t, "ccy-held is not running in ccy's tmux as the seat's session, so there is nothing to attach.")
}

// A session of the holder's name that ccy's tmux lists is not the holder unless its seat lock is
// held (the board's HolderRuns): its lines say so and Remove and Park run nothing against it.
func TestAV2SeatRowWhoseHolderIsNotTheKeeperIsNeverActedOn(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	r.snap.Live[v2Held] = 0
	row := v2SeatRow(v2Held, "-")
	why := ": unavailable, it is not running in ccy's tmux"
	want := []string{attachLine + why, helpLabel, removeLine + why, parkLine + why}
	if got := h.labels(r, row); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	for _, id := range []string{actRemove, actPark, actAttach} {
		if _, err := r.do(context.Background(), id, row); err != nil {
			t.Fatal(err)
		}
	}
	h.wantRuns(t)
}
