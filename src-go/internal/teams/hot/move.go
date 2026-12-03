package hot

import (
	"context"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/systemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// move is H24: add to the new team (H22), then remove from the old one (H23), under one change
// lock. A failed add leaves the old team untouched; a failed remove leaves the session in both,
// and the same move again finishes it (each half is idempotent, H19).
func (x *Hot) move(ctx context.Context, t *target, r request) term.ExitCode {
	if code, ok := x.coordinatorSaid(ctx, t, r); !ok {
		return code
	}
	if code, proceed := x.confirm(ctx, moveQuestion(t.session, r.team, r.to), r.yes); !proceed {
		return code
	}
	// The one question is answered, so neither half asks: a half's own "no" would return exit 0
	// that this function could not tell from a finished half.
	r.yes = true
	add := r
	add.role, add.demoteCurrent = "", false
	if code := x.addTo(ctx, t, add, r.to, r.toSeat); code != term.ExitOK {
		x.say("Not moved: " + t.session + " is still in " + r.team + ", and nothing else was changed.")
		return code
	}
	if code := x.removeFrom(ctx, t, r, r.team); code != term.ExitOK {
		x.say(t.session + " is in " + r.to + ", and the move out of " + r.team + " is not finished: run the same move again to finish it.")
		return code
	}
	x.say(fmt.Sprintf(movedText, t.session, r.to, r.team))
	return term.ExitOK
}

// moveQuestion is the one question a move asks: both halves are covered by it.
func moveQuestion(session, from, to string) string {
	return fmt.Sprintf("Move %s from %s to %s? It is added to %s, then removed from %s (its member there says goodbye).", session, from, to, to, from)
}

// coordinatorSaid refuses, before the add changes anything, what the remove half would refuse
// for the old team's coordinator: no --coordinator and no terminal to ask on, or a hand-to
// that names no member or several (H23 step 2). A question it cannot have answered stops the
// move with its cause before anything is changed: it is never taken as "not the coordinator".
func (x *Hot) coordinatorSaid(ctx context.Context, t *target, r request) (term.ExitCode, bool) {
	seat, in := seatOf(t.desired.Seats, r.team)
	handingTo := strings.HasPrefix(r.coordinator, coordHandTo)
	if !in || r.coordinator == coordDemote || (r.coordinator == "" && x.interactive()) {
		return term.ExitOK, true
	}
	unread := func(what string, err error) (term.ExitCode, bool) {
		x.mark(markFailed, "team "+r.team+": "+what+" could not be read, so whether seat "+seat+
			" is its coordinator is unknown: "+err.Error()+"; nothing was changed.")
		return term.ExitFailure, false
	}
	state, err := x.Host.Systemd.HomeserverState(ctx, r.team)
	if err != nil {
		return unread("whether its homeserver is up", err)
	}
	if state != systemd.HomeserverUp {
		return term.ExitOK, true
	}
	_, handle, err := x.seatHeld(ctx, t, r.team, seat)
	if err != nil {
		return unread("its seat lock", err)
	}
	if handle == "" {
		return term.ExitOK, true
	}
	roster, err := x.Host.Bus.List(ctx, r.team)
	if err != nil {
		return unread("its members", err)
	}
	if m, found := roster.Member(handle); !found || m.Role != agentbus.RoleCoordinator {
		return term.ExitOK, true
	}
	if !handingTo {
		return x.usageError("seat " + seat + " is " + r.team + "'s coordinator: say what becomes of the role with " +
			"--coordinator=demote (no one has it), or hand it to another member from ccy-teams (the session's Change role); nothing was changed."), false
	}
	if _, why := handTo(roster, strings.TrimPrefix(r.coordinator, coordHandTo), handle); why != "" {
		return x.usageError(why + " Nothing was changed."), false
	}
	return term.ExitOK, true
}
