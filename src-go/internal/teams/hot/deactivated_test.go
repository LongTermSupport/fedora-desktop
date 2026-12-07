package hot

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Plan 00282, the v1 deactivation (V1Deactivated, which teams.Wire sets): adding a running
// agent-bus session to a team, or moving it to another, is refused with 78 before anything
// changes; taking it out of a team still works.
func TestAV1SessionIsNotAddedOrMovedOnceV1IsDeactivated(t *testing.T) {
	for _, args := range [][]string{
		{"add", session, "alpha/3", "--yes"},
		{"move", session, "beta", "alpha", "--yes"},
	} {
		r := newRig(t, membership.Seat{Team: "beta", Seat: "1"})
		r.x.V1Deactivated = true
		code := r.run(t, args...)
		if code != term.ExitConfig || !strings.Contains(r.ErrOut.String(), "agent-bus (v1) teams are deactivated") ||
			!strings.Contains(r.ErrOut.String(), "which ccy-teams create makes") {
			t.Errorf("%q: exit %d:\n%s", args, code, r.ErrOut.String())
		}
		if d := r.desired(t); d.Generation != 1 || !slices.Equal(d.Seats, []membership.Seat{{Team: "beta", Seat: "1"}}) {
			t.Errorf("%q: desired changed: %+v", args, d)
		}
	}
	r := newRig(t, membership.Seat{Team: "beta", Seat: "1"})
	r.x.V1Deactivated = true
	if code := r.run(t, "remove", session, "beta", "--yes"); code != term.ExitOK || strings.Contains(r.ErrOut.String(), "deactivated") {
		t.Fatalf("remove: exit %d:\n%s", code, r.ErrOut.String())
	}
}
