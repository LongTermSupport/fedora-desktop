package board

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// Plan 00282 Task 2.5 (Port 6): a v2 team's humans are rows, read from the status record's humans.

func v2Humans() []status.Human {
	return []status.Human{
		{Name: "alice", State: "enrolled", Rooms: map[string]string{"main": "join"}, Devices: 2, LastSeenMS: 1_800_000_000_000},
		{Name: "bob", State: "enrolled", Rooms: map[string]string{"main": "join"}, Devices: 0},
		{Name: "carol", State: "removed", Rooms: map[string]string{}, Devices: 1},
	}
}

func TestAV2TeamsHumansAreRowsFromItsStatusRecord(t *testing.T) {
	h := populated(t)
	h.WriteV2StatusWithHumans(t, teamtest.V2Team, true, v2Humans(), teamtest.V2Member(v2Host, "ccy", false))
	h.On("systemctl is-active teamchat-server@"+teamtest.V2Team+".service", "active\n", 0)
	rows := collectRows(t, h)
	alice := onlyRowOf(t, rows, "alice")
	if alice.Kind != KindHuman || !alice.V2 || alice.Team != teamtest.V2Team || alice.State != "enrolled" ||
		alice.Session != "2 sessions" || alice.Handle != "-" || alice.Dir != "-" ||
		!strings.Contains(alice.Where, "teamchat (v2)") || !strings.Contains(alice.Where, "last health check") {
		t.Fatalf("alice %+v", alice)
	}
	if bob := onlyRowOf(t, rows, "bob"); bob.Session != "none" {
		t.Fatalf("bob %+v", bob)
	}
	if carol := onlyRowOf(t, rows, "carol"); carol.State != "removed" || carol.Session != "1 session" {
		t.Fatalf("carol %+v", carol)
	}
}

// A v2 team with no record has no human rows, and none are invented.
func TestAV2TeamWithoutARecordHasNoHumanRows(t *testing.T) {
	h := populated(t)
	withV2Team(t, h)
	for _, r := range collectRows(t, h) {
		if r.Kind == KindHuman && r.Team == teamtest.V2Team {
			t.Fatalf("a human row %+v", r)
		}
	}
}
