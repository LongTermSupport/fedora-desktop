package picker

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const v2Box = "proj.1+desk.lxc"

// withV2 puts teamtest.V2Team on the machine with one LXC seat, its session not online.
func (h rig) withV2(t *testing.T) {
	t.Helper()
	h.WriteV2Status(t, teamtest.V2Team, true, teamtest.V2Member(v2Box, status.KindLXC, false))
	h.WriteV2Lxc(t, teamtest.V2Team, teamtest.V2Seat(t, "box", "agent", "/srv/proj", 1, v2Box, lxcstate.StatusJoined, ""))
	h.On("systemctl is-active teamchat-server@"+teamtest.V2Team+".service", "active\n", 0)
	// Offers asks root's LXC without a password: none here, so the line is kept and its choice
	// says why.
	h.OnErr("sudo -n lxc-ls", "sudo: a password is required\n", 1)
}

// TC1, TC17: a v2 team's row offers only what reaches a v2 team (compact, add a running session,
// help), then Restart and Close every session last, as both end sessions; no v1 flow (apply, remove, Element, adding a
// member) is offered on it.
func TestAV2TeamsRowOffersOnlyWhatReachesIt(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	var team board.Row
	for _, row := range r.snap.Rows {
		if row.Team == teamtest.V2Team && row.Kind == board.KindTeam {
			team = row
		}
	}
	want := []string{
		"Open " + teamtest.V2Team + " in Element",
		"Compact every session of " + teamtest.V2Team + " (stays open)",
		"Add a running session to " + teamtest.V2Team,
		"Edit settings", "Add an LXC container's agent to " + teamtest.V2Team, helpLabel,
		"Restart the team's desktop sessions",
		"Close every session of " + teamtest.V2Team + " (compact, then exit)",
		"Take " + teamtest.V2Team + " down",
	}
	if got := h.labels(r, team); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
}

// recordedWizards is the V2Wizards that records which wizard ran for which team; Create's exit is
// code.
type recordedWizards struct {
	ran  []string
	code term.ExitCode
}

func (w *recordedWizards) Create(context.Context) term.ExitCode {
	w.ran = append(w.ran, "create")
	return w.code
}

func (w *recordedWizards) Settings(_ context.Context, team string) term.ExitCode {
	w.ran = append(w.ran, "settings "+team)
	return term.ExitOK
}

func (w *recordedWizards) LXCAdd(_ context.Context, team string) term.ExitCode {
	w.ran = append(w.ran, "lxc-add "+team)
	return term.ExitOK
}

func (w *recordedWizards) Remove(_ context.Context, team string) term.ExitCode {
	w.ran = append(w.ran, "remove "+team)
	return term.ExitOK
}

// Task 2.6: a v2 team row's Edit settings, Add an LXC container's agent and Take down run the v2
// wizards, never the v1 flows, and the team's seat Remove stays the seat's.
func TestAV2TeamsRowRunsTheV2Wizards(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	w := &recordedWizards{}
	r.p.V2Wizards = w
	team := h.row(t, r.snap, board.NoDescription)
	for _, row := range r.snap.Rows {
		if row.Team == teamtest.V2Team && row.Kind == board.KindTeam {
			team = row
		}
	}
	for _, id := range []string{actSettings, actLxc, actRemove} {
		if _, err := r.do(context.Background(), id, team); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	want := []string{"settings " + teamtest.V2Team, "lxc-add " + teamtest.V2Team, "remove " + teamtest.V2Team}
	if !slices.Equal(w.ran, want) {
		t.Fatalf("ran %q, want %q", w.ran, want)
	}
}

// TC16: a v2 LXC seat's row offers starting its session where the start can work, and help.
func TestAV2LxcSeatsRowOffersItsStartWhereItCanWork(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	row := h.row(t, r.snap, v2Box)
	r.lxcStarts[lxcStartKey(row)] = true
	want := []string{"Start its session in its LXC container", helpLabel}
	if got := h.labels(r, row); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	r.lxcStarts[lxcStartKey(row)] = false
	if got := h.labels(r, row); !slices.Equal(got, []string{helpLabel}) {
		t.Fatalf("menu %q, want help alone", got)
	}
}

// The list's heading counts a v2 team as a team.
func TestTheListHeadingCountsAV2Team(t *testing.T) {
	h := newRig(t)
	h.withV2(t)
	r := h.run1(t)
	if got := r.listHeading().Context; got != "2 teams" {
		t.Fatalf("heading context %q", got)
	}
}
