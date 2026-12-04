package conversation

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
)

// unreadTranscripts makes the ccy transcript folder of checkout a link to itself, so a stat of a
// transcript in it fails with ELOOP (as root too): it could not be looked at, which is not that it
// is not there.
func unreadTranscripts(t *testing.T, checkout string) {
	t.Helper()
	dir := filepath.Join(checkout, ".claude/ccy/projects/-workspace")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("-workspace", dir); err != nil {
		t.Fatal(err)
	}
}

// notAbsence holds err to be the looking-at failure: ELOOP kept, no "no transcript" treatment.
func notAbsence(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no error", what)
	}
	if !errors.Is(err, syscall.ELOOP) {
		t.Errorf("%s: %v does not carry the stat error", what, err)
	}
	if errors.Is(err, errNoTranscript) || strings.Contains(err.Error(), "is not there") || strings.Contains(err.Error(), "has no transcript") {
		t.Errorf("%s: %v takes an unreadable transcript for an absent one", what, err)
	}
}

// conversation.go: a transcript that could not be looked at is not "no transcript", so a record
// marked fresh-if-no-conversation is refused, not started fresh over a conversation that is there,
// and the seat sweep keeps the seat.
func TestStartPlanRefusesAMarkedRecordWhoseTranscriptCannotBeLookedAt(t *testing.T) {
	rec := ccyCase(t, "--teams", "1@alpha")
	rec.FreshIfNoConversation = true
	unreadTranscripts(t, rec.Dir)
	got, err := StartPlan(rec, none)
	if err == nil && got.Fresh {
		t.Fatalf("StartPlan started fresh over an unreadable transcript: %+v", got)
	}
	notAbsence(t, "StartPlan", err)
	if Unresumable(err) {
		t.Errorf("%v frees the seat", err)
	}
}

// seatrecord.go TranscriptOf: the looking-at error, not "is not there".
func TestTranscriptOfAnUnreadableTranscriptIsNotAnAbsence(t *testing.T) {
	w := newWorld(t)
	unreadTranscripts(t, w.checkout)
	_, err := TranscriptOf(membership.KindCcy, w.checkout, id, w.where())
	notAbsence(t, "TranscriptOf", err)
}

// RepairLauncher with no record asks both launchers: an unreadable ccy transcript is not an
// absence, so the cc one is not picked on its own.
func TestRepairLauncherDoesNotPickTheOtherWhenOneCannotBeLookedAt(t *testing.T) {
	w := newWorld(t)
	unreadTranscripts(t, w.checkout)
	w.ccTranscript(id)
	l, path, err := RepairLauncher(w.checkout, "1@alpha", id, w.where())
	if err == nil {
		t.Fatalf("RepairLauncher picked %s (%s) past an unreadable ccy transcript", l, path)
	}
	notAbsence(t, "RepairLauncher", err)
}

// seatrecord.go fromSeatRecords: an unreadable transcript is not CaseNoTranscript.
func TestForSeatsAnUnreadableTranscriptIsNotCaseNoTranscript(t *testing.T) {
	w := newWorld(t)
	w.transcriptFor(id)
	w.record("1@alpha", id, SourceLaunch)
	unreadTranscripts(t, w.checkout)
	_, err := w.forSeats("1@alpha")
	notAbsence(t, "ForSeats", err)
	var seatErr *SeatError
	if errors.As(err, &seatErr) && seatErr.Case == CaseNoTranscript {
		t.Errorf("case %s for an unreadable transcript", seatErr.Case)
	}
}

// A session record's conversation whose transcript cannot be looked at is not the untaken-
// transcript case either.
func TestForSeatsOfASessionWithAnUnreadableTranscriptIsNotCaseNoTranscript(t *testing.T) {
	w := newWorld(t)
	w.v1Session("ccy-proj", id, "1791000000000", "4@alpha")
	w.transcriptFor(id)
	unreadTranscripts(t, w.checkout)
	_, err := w.forSeats("4@alpha")
	if err == nil || seatCase(t, err) == CaseNoTranscript || errors.Is(err, errNoTranscript) {
		t.Fatalf("ForSeats = %v, want a refusal that is not the no-transcript case", err)
	}
}
