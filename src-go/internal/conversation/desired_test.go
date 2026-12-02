package conversation

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// DesiredOf reads a session's desired membership from the owner's seat store: its seats when
// there is one, found false when there is none or the name is not one a seat store can hold, and
// an error for a file that cannot be read as one.
func TestDesiredOfReadsTheSessionsMembershipRecord(t *testing.T) {
	w := newWorld(t)
	w.v2Session("session-a", otherID, 1, "1@team-x", "2@team-y")
	d, found, err := DesiredOf("session-a", w.where().Getenv)
	if err != nil || !found || len(d.Seats) != 2 || d.Seats[0].Team.String() != "team-x" || d.Seats[1].Seat != "2" {
		t.Fatalf("DesiredOf = %+v, %v, %v", d, found, err)
	}
	if _, found, err := DesiredOf("session-b", w.where().Getenv); found || err != nil {
		t.Fatalf("a session with no record: %v, %v", found, err)
	}
	if _, found, err := DesiredOf("not a session name/..", w.where().Getenv); found || err != nil {
		t.Fatalf("a name no seat store holds: %v, %v", found, err)
	}
	name, err := paths.ParseSessionName("session-c")
	if err != nil {
		t.Fatal(err)
	}
	write(t, w.store.DesiredFile(name), "{")
	if _, _, err := DesiredOf("session-c", w.where().Getenv); err == nil || !strings.Contains(err.Error(), "desired.json") {
		t.Fatalf("a broken record is an error naming it, got %v", err)
	}
	if _, _, err := DesiredOf("session-a", func(string) string { return "" }); err == nil {
		t.Fatal("no home: the seat store cannot be found, which is an error")
	}
}
