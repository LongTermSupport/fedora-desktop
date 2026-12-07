package chooser

import (
	"slices"
	"strings"
	"testing"
)

// lts-agentic-ccy#113: `cc --teams --resume` reached choose-teams with no list, and the machine's
// one team, a v1 team covering the checkout, was taken without a list. With v1 deactivated
// (Plan 00282) no agent-bus team is offered or taken: a checkout whose only team is v1 is
// refused (78), naming the teamchat route, with no list, no seat question and no payload.
func TestAnEmptyListWhoseOnlyTeamIsV1IsRefusedNotTaken(t *testing.T) {
	for _, kind := range []string{"--type=host", "--type=podman"} {
		r := newRig(t, alphaCovers)
		r.c.V1Deactivated = true
		exit(t, r.run(kind), exitConfig, r)
		r.lacksOutput(t)
		contains(t, "stderr", r.stderr(), "agent-bus (v1) teams are deactivated", "which ccy-teams create makes")
		if strings.Contains(r.stderr(), "Team alpha works on") || len(r.Script.Rows) != 0 || r.seatsAsked != nil {
			t.Fatalf("%s: alpha was offered or taken: rows %v, seats %v\n%s", kind, r.Script.Rows, r.seatsAsked, r.stderr())
		}
	}
}

// A v1 team named alone is refused (78) before its seats are offered.
func TestAV1TeamNamedAloneIsNotOffered(t *testing.T) {
	r := newRig(t, alphaCovers)
	r.c.V1Deactivated = true
	exit(t, r.run("--type=host", "alpha"), exitConfig, r)
	r.lacksOutput(t)
	contains(t, "stderr", r.stderr(), "team alpha is not a teamchat (v2) team here", "agent-bus (v1) teams are deactivated")
	if r.seatsAsked != nil {
		t.Fatalf("seats asked: %v", r.seatsAsked)
	}
}

// Beside teamchat teams, the v1 teams are not rows of the list.
func TestTheListOffersNoV1TeamOnceV1IsDeactivated(t *testing.T) {
	r := newTeamchatRig(t, alphaCovers+betaWiden, map[string][]string{v2Team: {"2"}, "lts-other": {"1", "3"}})
	r.c.V1Deactivated = true
	r.Script.Fzf = []string{"|" + v2Team}
	exit(t, r.run("--type=podman"), 0, r.rig)
	rows := r.Script.Rows[0]
	if slices.ContainsFunc(rows, func(row string) bool {
		return strings.HasPrefix(row, "alpha") || strings.HasPrefix(row, "beta")
	}) {
		t.Fatalf("a v1 team is a row: %q", rows)
	}
	if r.payload.String() != "2@"+v2Team+"\n" {
		t.Fatalf("payload %q", r.payload.String())
	}
}
