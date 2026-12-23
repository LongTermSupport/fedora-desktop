package apply

import (
	"context"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// OpFailoverReturning names the run that sets or withdraws the returning marker.
const OpFailoverReturning = "failover.returning"

// RunReturning sets (on) or withdraws the failover's returning marker (Plan 00002): the primary is
// back, and the stand-in acting for it hands back after the wait. The marker is set only while a
// seat the declaration names a standby acts, so it can never name a primary that already leads;
// withdrawing an unset marker is no failure. A pending operation is finished instead, and the
// marker is left for the tick to decide again from a new reading. Setting it also needs the declared
// coordinator read online by this run, so a primary that left again after the tick's reading leaves
// the marker unset. The roster is published with
// the marker, so the members read it from the roster they already follow.
func RunReturning(ctx context.Context, d Deps, team declare.Team, on bool) (Result, error) {
	r := newRun(d, team, OpFailoverReturning)
	err := r.returning(ctx, on)
	r.res.Rooms = r.files.rooms
	return r.res, withOp(err, OpFailoverReturning)
}

func (r *run) returning(ctx context.Context, on bool) error {
	if err := r.loadApplied(); err != nil {
		return err
	}
	f := r.files.roster
	if f.Pending != nil {
		return r.rollForward(ctx)
	}
	if on && !slices.Contains(r.team.Standbys, f.Coordinator) {
		return refused(StepRoles, fmt.Errorf("the returning marker is set only while a stand-in acts, and the acting coordinator is %q", f.Coordinator))
	}
	if f.Returning == on {
		return nil
	}
	if on {
		if err := r.primaryOnline(ctx); err != nil {
			return err
		}
	}
	r.setReturning(on)
	if err := r.save(StepRoles); err != nil {
		return err
	}
	r.note(fmt.Sprintf("returning %v", on))
	return r.converge(ctx, StepRooms)
}

// primaryOnline refuses, before any write, a returning marker while the declared coordinator is not
// seen online: the tick that asked read the presence a moment ago, and the marker starts the
// stand-in's hand-back, so the child verb reads it again. A presence that cannot be read, or that
// the homeserver has never recorded, is no verdict that the primary is back, so it refuses too. A
// primary read as not online is a refusal (drift); a read that failed is a plain failure, so the
// tick treats it as an error to try again from a new reading, not as a decision about the primary.
func (r *run) primaryOnline(ctx context.Context) error {
	primary := r.team.Coordinator
	state, found, err := r.d.Admin.Presence(ctx, r.userID(primary))
	if err != nil {
		return fmt.Errorf("reading the presence of the primary %s: %w", primary, err)
	}
	if !found || state != "online" {
		return refused(StepRoles, fmt.Errorf("the primary %s is not online (presence %q, recorded %v): the returning marker waits for it", primary, state, found))
	}
	return nil
}

// checkStandIn refuses, before any write, a declaration that omits the seat acting as a stand-in: the
// declared coordinator may be away, and handing the role back at once would leave an absent seat as
// the coordinator. The stand-in stays named until it is the declared coordinator or the health tick
// hands the role back after the primary has returned.
func (r *run) checkStandIn(context.Context) error {
	f := r.files.roster
	acting := f.Coordinator
	if f.StandingFor == "" || acting == "" || acting == r.team.Coordinator || slices.Contains(r.team.Standbys, acting) {
		return nil
	}
	return refused(StepRoles, fmt.Errorf("%s is acting as the coordinator, standing in for %s: keep it in standbys until the coordinator has returned, or declare it the coordinator", acting, f.StandingFor))
}

// standingFor is whom the acting seat stands in for: the declared coordinator, or "" when the acting
// seat is the declared coordinator. It only reads; assignActing writes the roster file's mark.
func (r *run) standingFor() string {
	if r.files.roster.Coordinator == r.team.Coordinator {
		return ""
	}
	return r.team.Coordinator
}

// setReturning is the one place the roster file's returning marker is written.
func (r *run) setReturning(on bool) { r.files.roster.Returning = on }
