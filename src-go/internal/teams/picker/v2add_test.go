package picker

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// Plan 00282 Task 2.2: a running session is added to a v2 (teamchat) team, moved between two,
// and repaired from the picker; each line runs `ccy-teams session` on a v2 session, and none
// answers "not built".

const v2Other = "teamtwo"

// withTwoV2 is withV2 with a second v2 team, so a session can be moved between two.
func (h rig) withTwoV2(t *testing.T) {
	t.Helper()
	h.withV2(t)
	h.WriteV2Status(t, v2Other, true, teamtest.V2Member("proj.2+desk.lxc", status.KindLXC, false))
	h.WriteV2Lxc(t, v2Other, teamtest.V2Seat(t, "box", "agent", "/srv/proj", 1, "proj.2+desk.lxc", lxcstate.StatusJoined, ""))
	h.On("systemctl is-active teamchat-server@"+v2Other+".service", "active\n", 0)
}

// v2Session is ccy-proj running on teamchat, in the first v2 team.
func (h rig) v2Session() hot.Session {
	s := h.seated()
	s.V2 = true
	s.Teams = []hot.Cell{{Team: teamtest.V2Team, Seat: "1", Role: "-"}}
	return s
}

// A v2 team's Add a running session lists the running sessions, refuses one on agent-bus by name,
// and runs `session add <session> <team>`: ccy-teams chooses the seat from the team's pool, and
// no v1 seat or role is asked.
func TestAddARunningSessionToAV2TeamRunsSessionAdd(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	v1 := h.plain()
	v1.Name = "ccy-v1"
	other := h.other()
	other.V2 = true
	h.ses.list = []hot.Session{v1, other}
	h.Script.Fzf = []string{"|ccy-v1", "|ccy-other"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actAddRunning, v2TeamRow(t, r)); err != nil {
		t.Fatal(err)
	}
	h.wantRuns(t, []string{"add", "ccy-other", teamtest.V2Team})
	h.wantErr(t, "ccy-v1 runs on agent-bus (v1) teams, and "+teamtest.V2Team+" is a teamchat (v2) team.")
}

// A session already in the v2 team is refused with the seat it holds.
func TestAddARunningSessionToAV2TeamRefusesOneAlreadyInIt(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	h.ses.list = []hot.Session{h.v2Session()}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actAddRunning, v2TeamRow(t, r)); err != nil {
		t.Fatal(err)
	}
	h.wantErr(t, "ccy-proj is already in "+teamtest.V2Team+" as seat 1")
	h.wantRuns(t)
}

// The v2 session's menu offers the add, the move out of its team, Attach, Repair and Remove, and
// no "not built" line.
func TestTheMenuOfAV2SessionOffersAddMoveAndRepair(t *testing.T) {
	h := newRig(t)
	h.withTwoV2(t)
	s := h.v2Session()
	r := h.run1(t)
	got := untagged(menuLines(r.sessionChoices(s)))
	want := []string{
		"Add to a team", "Move to another team",
		unavailable("Attach", r.sessionRefusal(s.Name)),
		"Repair (check that its keeper holds its seats)", "Remove from " + teamtest.V2Team,
		"Remove from " + teamtest.V2Team + " and park its member",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
}

// Remove and park runs `session remove --park`: the seat leaves and its member is parked through
// teamchat-admin, with no coordinator question (a coordinator's seat is refused by the command).
func TestRemovingAndParkingAV2SessionsMemberRunsSessionRemovePark(t *testing.T) {
	h := newRig(t)
	h.withTwoV2(t)
	s := h.v2Session()
	h.ses.list = []hot.Session{s}
	r := h.run1(t)
	line := "Remove from " + teamtest.V2Team + " and park its member"
	i := slices.IndexFunc(r.sessionChoices(s), func(c sessionChoice) bool { return c.line == line })
	if i < 0 {
		t.Fatalf("no %q line", line)
	}
	if _, err := r.sessionChoices(s)[i].do(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.wantRuns(t, []string{"remove", s.Name, teamtest.V2Team, "--park"})
}

// Add to a team on a v2 session offers the v2 teams only, and runs `session add`.
func TestAddingAV2SessionToATeamFromItsMenuRunsSessionAdd(t *testing.T) {
	h := newRig(t)
	h.withTwoV2(t)
	s := h.v2Session()
	h.ses.list = []hot.Session{s}
	r := h.run1(t)
	h.Script.Fzf = []string{"|" + v2Other}
	if _, err := r.addToTeam(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	h.wantRuns(t, []string{"add", s.Name, v2Other})
	for _, row := range untagged(h.Script.Rows[0]) {
		if len(row) >= 5 && row[:5] == "alpha" {
			t.Fatalf("a v1 team was offered to a v2 session: %q", h.Script.Rows[0])
		}
	}
}

// Move from a v2 team asks the new team and runs `session move`, with no coordinator question.
func TestMovingAV2SessionFromItsMenuRunsSessionMove(t *testing.T) {
	h := newRig(t)
	h.withTwoV2(t)
	s := h.v2Session()
	r := h.run1(t)
	h.Script.Fzf = []string{"|" + v2Other}
	if _, err := r.moveTeams(context.Background(), s, s.Teams[0]); err != nil {
		t.Fatal(err)
	}
	h.wantRuns(t, []string{"move", s.Name, teamtest.V2Team, v2Other})
}

// Repair on a v2 session runs `session repair`.
func TestRepairingAV2SessionFromItsMenuRunsSessionRepair(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	s := h.v2Session()
	r := h.run1(t)
	for _, c := range r.sessionChoices(s) {
		if c.line == "Repair (check that its keeper holds its seats)" {
			if _, err := c.do(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
	}
	h.wantRuns(t, []string{"repair", s.Name})
}

// A v2 session that cannot be changed while it runs is offered no change.
func TestAV2SessionThatCannotBeChangedIsOfferedNoChange(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	s := h.v2Session()
	s.Controllable = false
	r := h.run1(t)
	for _, c := range r.sessionChoices(s) {
		if c.line != unavailable("Attach", r.sessionRefusal(s.Name)) {
			t.Fatalf("a change is offered: %q", c.line)
		}
	}
}

// menuLines is the lines of a session's menu.
func menuLines(cs []sessionChoice) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.line
	}
	return out
}

// v2TeamRow is the team row of the first v2 team.
func v2TeamRow(t *testing.T, r *run) board.Row {
	t.Helper()
	for _, row := range r.snap.Rows {
		if row.Team == teamtest.V2Team && row.Kind == board.KindTeam {
			return row
		}
	}
	t.Fatalf("no row for team %s", teamtest.V2Team)
	return board.Row{}
}
