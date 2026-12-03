package chooser

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// v2SummaryRig is the teamchat rig with the summary's probe, which must never be asked about a
// teamchat team: agent-bus's seat list does not know it.
type v2SummaryRig struct {
	*teamchatRig

	probed []string
}

func newV2SummaryRig(t *testing.T, seats map[string][]string) *v2SummaryRig {
	t.Helper()
	s := &v2SummaryRig{teamchatRig: newTeamchatRig(t, alphaCovers, seats)}
	s.c.Probe = func(_ context.Context, team, seat, _ string) (bool, string, error) {
		s.probed = append(s.probed, seat+"@"+team)
		return false, "worker", nil
	}
	return s
}

func (s *v2SummaryRig) summary(args ...string) term.ExitCode {
	return s.c.Summary(context.Background(), args)
}

const v2Row = "Change team " + v2Team + " (seat 2, role unknown)"

// A remembered seat of a teamchat team that is still this checkout's and free is no problem, is
// not asked of agent-bus, and the launch goes ahead with it.
func TestASummaryOfATeamchatTeamKeepsAFreeSeat(t *testing.T) {
	s := newV2SummaryRig(t, map[string][]string{v2Team: {"2"}})
	s.Script.Gum = []string{launchAnswer}
	exit(t, s.summary("--type=podman", "--token=t", "--ssh=", "--network=", "--teams=2@"+v2Team+",1@alpha"), term.ExitOK, s.rig)
	contains(t, "screen", s.Script.GumLog[0], v2Row)
	if strings.Contains(s.Script.GumLog[0], " - NEEDS AN ANSWER") {
		t.Fatalf("a free seat is marked: %s", s.Script.GumLog[0])
	}
	if !slices.Equal(s.probed, []string{"1@alpha"}) {
		t.Fatalf("agent-bus was asked about %v", s.probed)
	}
	if want := "TEAMS\t2@" + v2Team + ",1@alpha\nROLES\talpha=worker\nASK\tnone\n"; s.payload.String() != want {
		t.Fatalf("payload %q, want %q", s.payload.String(), want)
	}
}

// A remembered seat a running session holds now is marked and answered from the pool.
func TestASummaryMarksAHeldTeamchatSeatAndChoosesAgain(t *testing.T) {
	s := newV2SummaryRig(t, map[string][]string{v2Team: {"2", "3"}})
	s.held["2"] = "other"
	marked := v2Row + " - NEEDS AN ANSWER: seat 2 is held by a running session"
	s.Script.Gum = []string{"CHOOSE:" + marked, "CHOOSE:" + s.row("3"), launchAnswer}
	exit(t, s.summary("--type=podman", "--token=t", "--ssh=", "--network=", "--teams=2@"+v2Team), term.ExitOK, s.rig)
	contains(t, "first screen", s.Script.GumLog[0], marked)
	if want := "TEAMS\t3@" + v2Team + "\n"; !strings.HasPrefix(s.payload.String(), want) {
		t.Fatalf("payload %q, want prefix %q", s.payload.String(), want)
	}
}

// A seat the checkout no longer has, and a pool that cannot be read, are each marked with why.
func TestASummaryMarksAMissingAndAnUnreadableTeamchatSeat(t *testing.T) {
	s := newV2SummaryRig(t, map[string][]string{v2Team: {"3"}})
	s.Script.Gum = []string{"ESC"}
	exit(t, s.summary("--type=podman", "--token=t", "--ssh=", "--network=", "--teams=2@"+v2Team), term.ExitOK, s.rig)
	contains(t, "missing", s.Script.GumLog[0], "NEEDS AN ANSWER: seat 2 is not a podman seat of this checkout")

	s = newV2SummaryRig(t, map[string][]string{v2Team: {"2"}})
	s.poolErr = errPool
	s.Script.Gum = []string{"ESC"}
	exit(t, s.summary("--type=podman", "--token=t", "--ssh=", "--network=", "--teams=2@"+v2Team), term.ExitOK, s.rig)
	contains(t, "unreadable", s.Script.GumLog[0], "NEEDS AN ANSWER: seat 2 could not be checked: the pool cannot be read")
}

// A cc (host) launch remembers a teamchat seat of its own kind: held, and not a seat here, are
// each marked, and the pool asked is the host one.
func TestAHostSummaryReadsTheHostPoolOfATeamchatTeam(t *testing.T) {
	s := newV2SummaryRig(t, map[string][]string{v2Team: {"2:host", "3:podman"}})
	s.held["2"] = "other"
	s.Script.Gum = []string{"ESC"}
	exit(t, s.summary("--type=host", "--token=t", "--ssh=", "--network=", "--teams=2@"+v2Team), term.ExitOK, s.rig)
	contains(t, "held", s.Script.GumLog[0], "NEEDS AN ANSWER: seat 2 is held by a running session")

	s = newV2SummaryRig(t, map[string][]string{v2Team: {"2:podman"}})
	s.Script.Gum = []string{"ESC"}
	exit(t, s.summary("--type=host", "--token=t", "--ssh=", "--network=", "--teams=2@"+v2Team), term.ExitOK, s.rig)
	contains(t, "other kind", s.Script.GumLog[0], "NEEDS AN ANSWER: seat 2 is not a host seat of this checkout")
	if len(s.probed) != 0 {
		t.Fatalf("agent-bus was asked about %v", s.probed)
	}
}
