package conversation

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/transcript"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
)

// Issue #448 defect 1, Plan 00266 Tasks B.1 and B.4: a seat record names the launcher that ran
// the seat, so a host cc seat's conversation is looked for where cc keeps it (Claude's own home),
// never in ccy's directory of the checkout, and a record with no launcher is ccy's, as every
// record before it was.

// ccTranscript plants the host cc transcript of sessionID for the world's checkout.
func (w *world) ccTranscript(sessionID string) string {
	w.t.Helper()
	dir, err := transcript.Dir(membership.KindCC, w.checkout, w.claude)
	if err != nil {
		w.t.Fatal(err)
	}
	path := filepath.Join(dir, sessionID+".jsonl")
	write(w.t, path, "{}\n")
	return path
}

func (w *world) recordOf(launcher, list, sessionID string) {
	w.t.Helper()
	if err := RecordSeatsOf(launcher, w.checkout, list, sessionID, SourceExit, recordMS); err != nil {
		w.t.Fatal(err)
	}
}

// A host cc session's end carries its conversation into its seats' records as cc's: the
// transcript is found under Claude's home, and the seats then resume it by a cc start.
func TestSyncSeatsOfACCSessionRecordsACCSeat(t *testing.T) {
	w := newWorld(t)
	w.v2Session("cc-proj", id, 1791000000000, "1@beta")
	if err := os.Remove(filepath.Join(w.checkout, ".claude/ccy/projects/-workspace", id+".jsonl")); err != nil {
		t.Fatal(err)
	}
	w.ccTranscript(id)
	got, err := SyncSession(membership.KindCC, w.checkout, "cc-proj", w.where(), recordMS)
	if err != nil || got.ID != id || got.Nothing != "" {
		t.Fatalf("SyncSession = %+v, %v; want %s carried", got, err, id)
	}
	data, err := os.ReadFile(SeatRecordPath(w.checkout, membership.Seat{Team: "beta", Seat: "1"}))
	if err != nil || !strings.Contains(string(data), `"launcher":"cc"`) {
		t.Fatalf("the seat record %q, %v does not name cc", data, err)
	}
	seated, err := ForSeatsOf(membership.KindCC, w.checkout, "1@beta", w.where())
	if err != nil || seated.ID != id || seated.Launcher != membership.KindCC {
		t.Fatalf("a cc start's seats = %+v, %v", seated, err)
	}
}

// A ccy record is written as every record before the field was, so an older reader reads it.
func TestACcySeatRecordNamesNoLauncher(t *testing.T) {
	w := newWorld(t)
	w.recordOf(membership.KindCcy, "1@alpha", id)
	data, err := os.ReadFile(SeatRecordPath(w.checkout, membership.Seat{Team: "alpha", Seat: "1"}))
	if err != nil || strings.Contains(string(data), "launcher") {
		t.Fatalf("a ccy seat record %q, %v names a launcher", data, err)
	}
}

// A start of one launcher never resumes the other's conversation: the refusal names the seats'
// launcher and how to start them with it.
func TestALaunchOfTheOtherLauncherIsRefusedInWords(t *testing.T) {
	w := newWorld(t)
	w.ccTranscript(id)
	w.recordOf(membership.KindCC, "1@alpha", id)
	_, err := w.forSeats("1@alpha")
	if seatCase(t, err) != CaseOtherLauncher || !strings.Contains(err.Error(), "cc --teams alpha") {
		t.Fatalf("a ccy start of a cc seat: %v", err)
	}
	w.transcriptFor(otherID)
	w.record("2@alpha", otherID, SourceLaunch)
	_, err = ForSeatsOf(membership.KindCC, w.checkout, "2@alpha", w.where())
	if seatCase(t, err) != CaseOtherLauncher || !strings.Contains(err.Error(), "ccy --teams alpha") {
		t.Fatalf("a cc start of a ccy seat: %v", err)
	}
}

// Seats whose records name different launchers are refused: which conversation is theirs cannot
// be told.
func TestSeatsOfTwoLaunchersAreRefused(t *testing.T) {
	w := newWorld(t)
	w.ccTranscript(id)
	w.transcriptFor(id)
	w.recordOf(membership.KindCC, "1@alpha", id)
	w.record("2@beta", id, SourceLaunch)
	if _, err := w.forSeats("1@alpha,2@beta"); seatCase(t, err) != CaseAmbiguous {
		t.Fatalf("two launchers: %v", err)
	}
}

// RecordSeatsOf takes the two launchers and nothing else, and a record naming another is refused.
func TestASeatRecordsLauncherIsCcyOrCC(t *testing.T) {
	w := newWorld(t)
	if err := RecordSeatsOf("bash", w.checkout, "1@alpha", id, SourceSet, recordMS); err == nil {
		t.Fatal("a launcher that is not ccy or cc was recorded")
	}
	write(t, SeatRecordPath(w.checkout, membership.Seat{Team: "alpha", Seat: "1"}),
		`{"v":1,"seat":"1","team":"alpha","session_id":"`+id+`","source":"set","written_ms":1,"launcher":"ccy"}`)
	if _, err := w.forSeats("1@alpha"); err == nil || errors.As(err, new(*SeatError)) {
		t.Fatalf("a record spelling ccy out: %v, want it refused as not a record", err)
	}
}

// SeatRan finds a cc seat's transcript under Claude's home.
func TestSeatRanOfACCSeat(t *testing.T) {
	w := newWorld(t)
	w.ccTranscript(id)
	w.recordOf(membership.KindCC, "1@alpha", id)
	ran, err := SeatRan(w.checkout, membership.Seat{Team: "alpha", Seat: "1"}, w.where())
	if err != nil || !ran.Recorded || ran.MS != recordMS || ran.Launcher != membership.KindCC {
		t.Fatalf("SeatRan = %+v, %v", ran, err)
	}
}

// Task B.1: a host cc record whose own record is gone resumes by its seats' cc record, and is
// refused, never resumed into a ccy transcript, by a ccy one.
func TestStartPlanResumesACCRecordByItsSeatRecord(t *testing.T) {
	w := newWorld(t)
	rec := registry.Record{Name: "cc-alpha-proj-4", Dir: w.checkout, Prefix: membership.KindCC, Restore: true, Args: []string{"--teams", "4@alpha"}}
	w.ccTranscript(otherID)
	w.recordOf(membership.KindCC, "4@alpha", otherID)
	got, err := StartPlan(rec, w.where())
	if err != nil || got.ID != otherID || !strings.Contains(got.Why, "seat") {
		t.Fatalf("StartPlan = %+v, %v; want %s resumed by its seats", got, err, otherID)
	}
	if !slices.Equal(got.Args[len(got.Args)-2:], []string{"--resume", otherID}) {
		t.Fatalf("args %q", got.Args)
	}
	w.transcriptFor(id)
	w.record("4@alpha", id, SourceLaunch)
	if got, err := StartPlan(rec, w.where()); err == nil || !strings.Contains(err.Error(), "ccy --teams alpha") {
		t.Fatalf("a cc record over a ccy seat record: %+v, %v", got, err)
	}
}

// A record marked fresh-if-no-conversation is still refused, never started fresh, while its
// seats name the other launcher's conversation: a fresh start would orphan it (review finding 3).
func TestStartPlanRefusesAMarkedRecordWhoseSeatsRanTheOtherLauncher(t *testing.T) {
	w := newWorld(t)
	rec := registry.Record{
		Name: "cc-alpha-proj-4", Dir: w.checkout, Prefix: membership.KindCC, Restore: true,
		FreshIfNoConversation: true, Args: []string{"--teams", "4@alpha"},
	}
	w.transcriptFor(id)
	w.record("4@alpha", id, SourceLaunch)
	got, err := StartPlan(rec, w.where())
	if err == nil || seatCase(t, err) != CaseOtherLauncher || !Unresumable(err) {
		t.Fatalf("a marked cc record over a ccy seat record: %+v, %v", got, err)
	}
}

// The repair's launcher: the one the seats' records name, else the one whose transcript holds
// the conversation; under both, or under neither, it is refused (review finding 4).
func TestLauncherOfTheRepair(t *testing.T) {
	w := newWorld(t)
	if _, _, err := RepairLauncher(w.checkout, "1@alpha", id, w.where()); err == nil {
		t.Fatal("no transcript anywhere was given a launcher")
	}
	want := w.ccTranscript(id)
	if l, path, err := RepairLauncher(w.checkout, "1@alpha", id, w.where()); err != nil || l != membership.KindCC || path != want {
		t.Fatalf("a cc transcript only: %q %q, %v", l, path, err)
	}
	w.transcriptFor(id)
	if _, _, err := RepairLauncher(w.checkout, "1@alpha", id, w.where()); err == nil || !strings.Contains(err.Error(), "both") {
		t.Fatalf("under both launchers: %v", err)
	}
	w.record("1@alpha", id, SourceLaunch)
	if l, _, err := RepairLauncher(w.checkout, "1@alpha", id, w.where()); err != nil || l != membership.KindCcy {
		t.Fatalf("a ccy record: %q, %v", l, err)
	}
}

// --set keeps the launcher the seats' records already name.
func TestSeatsLauncherIsTheirRecordsLauncher(t *testing.T) {
	w := newWorld(t)
	if got, err := SeatsLauncher(w.checkout, "1@alpha"); err != nil || got != "" {
		t.Fatalf("no record: %q, %v; want none named", got, err)
	}
	w.recordOf(membership.KindCC, "1@alpha", id)
	if got, err := SeatsLauncher(w.checkout, "1@alpha,2@beta"); err != nil || got != membership.KindCC {
		t.Fatalf("a cc record: %q, %v", got, err)
	}
	w.record("2@beta", id, SourceLaunch)
	if _, err := SeatsLauncher(w.checkout, "1@alpha,2@beta"); err == nil {
		t.Fatal("seats of two launchers were given one")
	}
	path, err := TranscriptOf(membership.KindCC, w.checkout, id, w.where())
	if err == nil || !strings.Contains(err.Error(), w.claude) {
		t.Fatalf("TranscriptOf a cc conversation with none: %q, %v", path, err)
	}
	want := w.ccTranscript(id)
	if path, err := TranscriptOf(membership.KindCC, w.checkout, id, w.where()); err != nil || path != want {
		t.Fatalf("TranscriptOf = %q, %v; want %s", path, err, want)
	}
}

// Seats no record names a launcher for (a cc session killed before cc-run wrote its seats'
// records) are answered by the session records under each launcher: the one that finds the
// conversation, refused when both or neither do, the refusal naming the launchers it applies to.
func TestForSeatsAskedOfBothLaunchers(t *testing.T) {
	w := newWorld(t)
	if got, asked, err := ForSeats(w.checkout, "1@beta", w.where()); err == nil || !errors.Is(err, ErrNoSeatConversation) ||
		!slices.Equal(asked, []string{membership.KindCcy, membership.KindCC}) {
		t.Fatalf("nothing anywhere: %+v %v, %v", got, asked, err)
	}
	w.v2Session("cc-proj", id, 1791000000000, "1@beta")
	if got, _, err := ForSeats(w.checkout, "1@beta", w.where()); err != nil || got.Launcher != membership.KindCcy || got.ID != id {
		t.Fatalf("a ccy transcript only: %+v, %v", got, err)
	}
	w.ccTranscript(id)
	if got, asked, err := ForSeats(w.checkout, "1@beta", w.where()); err == nil || !strings.Contains(err.Error(), "both") || len(asked) != 2 {
		t.Fatalf("under both launchers: %+v %v, %v", got, asked, err)
	}
	if err := os.Remove(filepath.Join(w.checkout, ".claude/ccy/projects/-workspace", id+".jsonl")); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ForSeats(w.checkout, "1@beta", w.where()); err != nil || got.Launcher != membership.KindCC || got.ID != id {
		t.Fatalf("a cc transcript only: %+v, %v", got, err)
	}
	w.recordOf(membership.KindCC, "1@beta", id)
	if got, asked, err := ForSeats(w.checkout, "1@beta", w.where()); err != nil || got.Launcher != membership.KindCC || len(asked) != 0 {
		t.Fatalf("a cc seat record: %+v %v, %v", got, asked, err)
	}
}
