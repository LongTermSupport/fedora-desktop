package hot

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/duty"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// TeamchatSeats is a running v2 (teamchat) session's seats, changed through its desired.json
// (C 3.7.5; teamchatlaunch.HotSeats): the seat a join takes, the join and the leave, a failed
// join put back, the keeper's report that it holds a seat, and a seat's release.
type TeamchatSeats interface {
	Desired() state.Desired
	Choose(team, given string) (string, string, error)
	Join(ctx context.Context, team, seat string) error
	Leave(team string) (state.DesiredSeat, error)
	Put(seats []state.DesiredSeat) error
	Applied(team, seat string) (bool, string, error)
	Release(ctx context.Context, team string) (bool, error)
	// Handle is the member handle of the seat the session holds in team, which teamchat-admin's
	// member verbs take; read before the seat is released.
	Handle(ctx context.Context, team string) (string, error)
	// Left is the seat the session last left in team (its released farewell), read from the
	// checkout's pool: its member handle and the session that holds it now ("" free); found is
	// false when the session left no seat of team that the pool still has.
	Left(team string) (handle, heldBy string, found bool, err error)
	// Parked records that the member of the seat the session last left in team is parked, so
	// Left no longer names it.
	Parked(team string) error
}

// MemberAdmin is teamchat-admin's member verbs on this machine (memberadmin.Admin); nil while
// they are not wired, which refuses `remove --park` by name.
type MemberAdmin interface {
	// Ready makes sudo's credential available, asked before anything is changed.
	Ready(ctx context.Context) error
	Park(ctx context.Context, team, handle string) error
}

// The refusals of what a v2 session does not do (register R41): each names teamchat and the way
// on, so none reads as v1's "launched without the kit".
const (
	v2VerbUnknown = "'session %s' is not a verb a teamchat (v2) session takes: add, remove, move, role and repair are"
	// v2RoleDeclared: a team's coordinator is a fact of its declaration, which only the team's play
	// applies (teamchat-admin team approve, team apply; role apply then pushes the roles), so no
	// session verb sets it. %s is what was asked, and what the seat is.
	v2RoleDeclared = "%s: a teamchat (v2) team's coordinator is declared, not set per session. Name it as `coordinator` of the team in " +
		"teamchat_teams (host_vars), then run the team's play: it approves and applies the declaration, and `teamchat-admin role apply` " +
		"pushes the roles to the team's rooms. ccy-teams does not edit the declaration"
	v2NoDuty      = "teamchat (v2) session %s records no duty for its seat of %s, so whether it is the coordinator is not known: relaunch the session, which records it"
	v2ParkNoAdmin = "--park needs teamchat-admin's member verbs, which this build has not wired: nothing was changed"
)

// ccOnTeamchat is the tmux pane pid of a session with no container and no cc membership that is a
// running cc session launched on teamchat: a cc record, its tmux pane live and a v2 desired
// membership in its checkout (a host seat's, so the seats it changes are host seats). It only
// reads; 0 is not one. A session with no record is not one, and its record is reported where
// resolve reads it.
func (x *Hot) ccOnTeamchat(ctx context.Context, session string) (int, error) {
	if x.Teamchat == nil {
		return 0, nil
	}
	store, err := x.Host.Registry()
	if err != nil {
		return 0, err
	}
	if rec, recErr := store.Get(session); recErr == nil && rec.Prefix == membership.KindCC {
		pid, err := x.panePID(ctx, session)
		if err != nil || pid == 0 {
			return 0, err
		}
		_, found, err := x.Teamchat(rec.Dir, session, membership.KindCC)
		if err != nil {
			return 0, fmt.Errorf("whether it runs on teamchat (v2) could not be read: %w", err)
		}
		if found {
			return pid, nil
		}
	}
	return 0, nil
}

// changeV2 runs a verb on a v2 session: add, remove, move, role and repair act on its desired.json
// and on teamchat-admin's member verbs. What only the team's declaration decides (who is the
// coordinator) is refused by name, before anything changes.
func (x *Hot) changeV2(ctx context.Context, t *target, r request) term.ExitCode {
	switch r.verb {
	case verbAdd:
		if r.role == agentbus.RoleCoordinator || r.demoteCurrent {
			return x.refuseV2(t, fmt.Sprintf(v2RoleDeclared, "add --role=coordinator and --demote-current"))
		}
		return x.addV2(ctx, t, r)
	case verbRemove:
		if code, ok := x.handOverV2(t, r, "remove"); !ok {
			return code
		}
		if r.park {
			return x.removeParkV2(ctx, t, r)
		}
		return x.removeV2(ctx, t, r)
	case verbMove:
		if code, ok := x.handOverV2(t, r, "move"); !ok {
			return code
		}
		return x.moveV2(ctx, t, r)
	case verbRole:
		return x.roleV2(t, r)
	case verbRepair:
		return x.repairV2(t)
	}
	return x.refuseV2(t, fmt.Sprintf(v2VerbUnknown, r.verb))
}

// dutyV2 is the session's duty in team, from its desired membership (the seat's duty the host
// derived from the team's declaration); in is false for a team the session is not in, and known
// false for a seat recorded with no duty.
func dutyV2(t *target, team string) (d duty.Duty, in, known bool) {
	i := slices.IndexFunc(t.v2.Desired().Seats, func(s state.DesiredSeat) bool { return s.Team.String() == team })
	if i < 0 {
		return "", false, false
	}
	d = t.v2.Desired().Seats[i].Duty
	return d, true, d.Valid()
}

// handOverV2 decides --coordinator of a remove or a move before anything changes. A seat that is
// not its team's coordinator has no role to hand on, so the option is said to be ignored; the
// coordinator's seat cannot hand it on from here (the declaration does), and a seat with no
// recorded duty cannot be told from it: both are refused.
func (x *Hot) handOverV2(t *target, r request, verb string) (term.ExitCode, bool) {
	if r.coordinator == "" {
		return term.ExitOK, true
	}
	d, in, known := dutyV2(t, r.team)
	switch {
	case !in:
		return term.ExitOK, true
	case !known:
		return x.refuseV2(t, fmt.Sprintf(v2NoDuty, t.session, r.team)), false
	case d == duty.Coordinator:
		return x.refuseV2(t, fmt.Sprintf(v2RoleDeclared, verb+" --coordinator of "+t.session+", "+r.team+"'s coordinator")), false
	}
	x.say("--coordinator is ignored: " + t.session + " is not the coordinator of " + r.team + ", so there is no role to hand on.")
	return term.ExitOK, true
}

// roleV2 is `session role` on a v2 session. The seat's duty is the declaration's: asking for the
// role it has is nothing to do, and any other role is a change of the declaration, refused by
// name. A host seat's role on the wire is a worker's.
func (x *Hot) roleV2(t *target, r request) term.ExitCode {
	d, in, known := dutyV2(t, r.team)
	switch {
	case !in:
		x.mark(markFailed, "role: "+t.session+" is not in "+r.team)
		return term.ExitFailure
	case !known:
		return x.refuseV2(t, fmt.Sprintf(v2NoDuty, t.session, r.team))
	}
	if (d == duty.Coordinator) == (r.role == agentbus.RoleCoordinator) {
		x.mark(markSkip, "role: "+t.session+" is "+roleWords(r.team, r.role)+" already")
		x.say("Nothing to do: " + t.session + " is " + roleWords(r.team, r.role) + ".")
		return term.ExitOK
	}
	return x.refuseV2(t, fmt.Sprintf(v2RoleDeclared, "role "+r.role+" for "+t.session+" in "+r.team+" (its duty is "+string(d)+")"))
}

// parkAgain is the way on of a park that did not finish: the same command, which, with the session
// out of the team, parks the member of the seat it left (parkLeftV2). No handle is typed (R90).
func parkAgain(t *target, r request) string {
	return "run ccy-teams session remove " + t.session + " " + r.team + " --park again"
}

// inTeamV2 is whether the session has a seat of team.
func inTeamV2(t *target, team string) bool {
	return slices.ContainsFunc(t.v2.Desired().Seats, func(s state.DesiredSeat) bool { return s.Team.String() == team })
}

// removeParkV2 is a v2 remove, then the member parked (teamchat-admin member park: its token
// revoked, its account kept). The handle is read from the seat store first, before the release
// takes the holding; nothing changes when it cannot be read or the verbs are not wired. A park
// that fails after the seat is out of the team says so, and the same command finishes it.
func (x *Hot) removeParkV2(ctx context.Context, t *target, r request) term.ExitCode {
	if x.Members == nil {
		return x.refuseV2(t, v2ParkNoAdmin)
	}
	if !inTeamV2(t, r.team) {
		return x.parkLeftV2(ctx, t, r)
	}
	handle, err := t.v2.Handle(ctx, r.team)
	if err != nil {
		x.mark(markFailed, "seat: "+err.Error())
		return term.ExitFailure
	}
	if err = x.Members.Ready(ctx); err != nil {
		x.mark(markFailed, "member "+handle+": "+lastLine(err)+"; nothing was changed")
		return term.ExitFailure
	}
	removed := x.removeSeatV2(ctx, t, r)
	switch {
	case removed.code != term.ExitOK && removed.left:
		x.say(t.session + " is out of " + r.team + " but its seat is not released (above), so its member is not parked: " +
			parkAgain(t, r) + " to release the seat and park its member.")
		return removed.code
	case removed.code != term.ExitOK || !removed.left:
		return removed.code
	}
	return x.parkV2(ctx, t, r, handle)
}

// parkV2 parks handle, the member of the seat the session left in r.team; a park that fails says
// what finishes it.
func (x *Hot) parkV2(ctx context.Context, t *target, r request, handle string) term.ExitCode {
	if err := x.Members.Park(ctx, r.team, handle); err != nil {
		x.mark(markFailed, "member "+handle+": "+lastLine(err))
		x.say(t.session + " is removed from " + r.team + " but not parked: " + parkAgain(t, r) + " to park it.")
		return term.ExitFailure
	}
	x.step(markDone, stepSession, handle+" parked: its token is revoked and its account kept (teamchat-admin member return brings it back)")
	if err := t.v2.Parked(r.team); err != nil {
		x.mark(markFailed, "membership: the park could not be recorded: "+err.Error())
		x.say(handle + " is parked, but the session's record of it is not written: the same command again would ask to park it again, and teamchat-admin refuses a parked member.")
		return term.ExitFailure
	}
	x.say("Parked. " + handle + " is no longer in " + r.team + " and cannot sign in until it is returned.")
	return term.ExitOK
}

// parkLeftV2 is --park for a session already out of r.team: the member of the seat it last left
// there (its released farewell) is parked, so the same command finishes a park that did not, and
// parks after a plain remove. The seat is found by the session and the team, never a typed handle.
// A seat it left that another session now holds is not parked; one it still holds (its release did
// not finish) is released first. A park that finishes is recorded on the seat's farewell, so the
// same command again has nothing to park; so has a session that left no seat of the team since its
// launch (a launch writes no farewells). A seat another session took and released meanwhile is
// still parked: it is the same member, free in the pool.
func (x *Hot) parkLeftV2(ctx context.Context, t *target, r request) term.ExitCode {
	handle, heldBy, found, err := t.v2.Left(r.team)
	switch {
	case err != nil:
		x.mark(markFailed, "seat: "+err.Error()+"; nothing was changed")
		return term.ExitFailure
	case !found:
		x.mark(markSkip, "team "+r.team+": "+t.session+" is not in it")
		x.say("Nothing to park: " + t.session + " is not in " + r.team + ", and no seat it left there since it was launched is waiting to be parked.")
		return term.ExitOK
	case heldBy != "" && heldBy != t.session:
		x.mark(markFailed, "seat: the seat "+t.session+" left in "+r.team+" is now held by "+heldBy+", so its member is not parked; nothing was changed")
		return term.ExitFailure
	}
	question := fmt.Sprintf("%s is no longer in %s. Park the member of the seat it left? Parking revokes the member's token (its account is kept; "+
		"teamchat-admin member return brings it back).", t.session, r.team)
	if code, proceed := x.confirm(ctx, question, r.yes); !proceed {
		return code
	}
	if err = x.Members.Ready(ctx); err != nil {
		x.mark(markFailed, "member "+handle+": "+lastLine(err)+"; nothing was changed")
		return term.ExitFailure
	}
	if heldBy == t.session {
		if _, err = t.v2.Release(ctx, r.team); err != nil {
			x.mark(markFailed, "session: the seat it left is not released: "+err.Error())
			x.say("Its member is not parked: " + parkAgain(t, r) + " once the session's keeper has let the seat go.")
			return seatCode(err)
		}
		x.step(markDone, stepSession, "the seat it left is released")
	}
	return x.parkV2(ctx, t, r, handle)
}

// moveV2 is H24 for a v2 session: the add to the new team, then the remove from the old one. A
// failed add leaves the old team untouched; a failed remove leaves the session in both, and the
// same move again finishes it (each half is idempotent).
func (x *Hot) moveV2(ctx context.Context, t *target, r request) term.ExitCode {
	if !slices.ContainsFunc(t.v2.Desired().Seats, func(s state.DesiredSeat) bool { return s.Team.String() == r.team }) {
		return x.usageError(t.session + " is not in " + r.team + ": nothing was changed.")
	}
	if code, proceed := x.confirm(ctx, moveQuestion(t.session, r.team, r.to), r.yes); !proceed {
		return code
	}
	// The one question is answered, so neither half asks: a half's own "no" is exit 0, which
	// this function could not tell from a finished half.
	r.yes = true
	add := r
	add.team, add.seat = r.to, r.toSeat
	add.role, add.demoteCurrent = "", false
	if code := x.addV2(ctx, t, add); code != term.ExitOK {
		x.say("Not moved: " + t.session + " is still in " + r.team + ", and nothing else was changed.")
		return code
	}
	removed := x.removeSeatV2(ctx, t, r)
	switch {
	case removed.code != term.ExitOK && removed.left:
		x.say(t.session + " is in " + r.to + " and no longer in " + r.team + "; the old seat is not released yet (above): the seat sweep releases it once the session's keeper lets it go.")
		return removed.code
	case removed.code != term.ExitOK:
		x.say(t.session + " is in " + r.to + ", and the move out of " + r.team + " is not finished: run the same move again to finish it.")
		return removed.code
	}
	x.say(fmt.Sprintf(movedText, t.session, r.to, r.team))
	return term.ExitOK
}

// repairV2 is H10 for a v2 session: a v2 keeper is the session's own parent process, so there is
// none to start again. It checks that the keeper holds every seat of the session (HotSeats.Applied)
// and, for one it does not, says which and that the session is relaunched.
func (x *Hot) repairV2(t *target) term.ExitCode {
	var failed []string
	if len(t.v2.Desired().Seats) == 0 {
		x.mark(markSkip, "keeper: no seats")
		x.say("Nothing to do: " + t.session + " is in no team, so there are no seats to check.")
		return term.ExitOK
	}
	for _, s := range t.v2.Desired().Seats {
		team := s.Team.String()
		held, why, err := t.v2.Applied(team, s.Seat)
		switch {
		case err != nil:
			failed = append(failed, fmt.Sprintf("seat %s of %s could not be checked: %v", s.Seat, team, err))
		case !held:
			failed = append(failed, fmt.Sprintf("seat %s of %s is not held: %s", s.Seat, team, why))
		}
	}
	if len(failed) == 0 {
		x.mark(markSkip, "keeper: holds every seat")
		x.say("Nothing to do: every seat of " + t.session + " is held by its keeper.")
		return term.ExitOK
	}
	for _, f := range failed {
		x.step(markFailed, stepKeeper, f)
	}
	x.say("A teamchat (v2) session's keeper is the session's own process and is not started again from outside: " +
		"end " + t.session + " and relaunch it from ccy; its record replays its seats.")
	return term.ExitFailure
}

func (x *Hot) refuseV2(t *target, why string) term.ExitCode {
	x.step(markFailed, fmt.Sprintf(stepSessionNamed, t.session), why)
	return exitConfig
}

// addV2 is H22 for a v2 session: the seat chosen from the pool, the record, the take and the next
// generation of desired.json, then the wait for the keeper to hold it; a seat not held is put
// back (the generation without it, the seat released, the record restored).
func (x *Hot) addV2(ctx context.Context, t *target, r request) term.ExitCode {
	before := t.v2.Desired().Seats
	if i := slices.IndexFunc(before, func(s state.DesiredSeat) bool { return s.Team.String() == r.team }); i >= 0 {
		if r.seat != "" && r.seat != before[i].Seat {
			return x.usageError(fmt.Sprintf("%s is already in %s as seat %s: one seat per team per session; remove it first.", t.session, r.team, before[i].Seat))
		}
		x.say(fmt.Sprintf(alreadyIn, t.session, r.team, before[i].Seat))
		return term.ExitOK
	}
	seatPart, handle, err := t.v2.Choose(r.team, r.seat)
	if err != nil {
		x.mark(markFailed, "seat: "+err.Error())
		return seatCode(err)
	}
	x.step(markDone, fmt.Sprintf(stepSeatNamed, seatPart), "free ("+handle+")")
	question := fmt.Sprintf("Add %s to %s as seat %s (%s)?", t.session, r.team, seatPart, handle)
	if code, proceed := x.confirm(ctx, question, r.yes); !proceed {
		return code
	}
	if err := x.writeRecord(t, append(v1Seats(before), membership.Seat{Team: r.team, Seat: seatPart}), ""); err != nil {
		return term.ExitFailure
	}
	if err := t.v2.Join(ctx, r.team, seatPart); err != nil {
		x.mark(markFailed, "seat "+seatPart+": "+err.Error())
		x.restoreRecordV2(t, before)
		return seatCode(err)
	}
	x.step(markDone, stepMembership, fmt.Sprintf(generationWritten, t.v2.Desired().Generation))
	if why, ended := x.waitV2(ctx, t, r.team, seatPart); why != "" {
		x.mark(markFailed, "session: "+why)
		x.putBackV2(ctx, t, before, r.team, ended)
		return term.ExitFailure
	}
	x.say(fmt.Sprintf(doneJoinedV2, r.team, handle))
	return term.ExitOK
}

// waitV2 waits, within Waits.Apply (the wait every add has), for the keeper to report the seat
// held at the generation written and the team's homeserver to have answered the session
// (HotSeats.Applied, R60), and is why not ("" joined) and whether the session ended meanwhile.
// The wait is not lengthened for a slow first answer: a join that has had none by then is not
// reported joined, it is put back with what was missing, and the same command can be run again.
func (x *Hot) waitV2(ctx context.Context, t *target, team, seatPart string) (string, bool) {
	start := x.Now()
	for {
		ended, err := x.ended(ctx, t)
		if err != nil {
			return fmt.Sprintf("seat %s: whether %s still runs could not be read: %v", seatPart, t.session, err), false
		}
		if ended {
			return fmt.Sprintf(endedDuringAdd, seatPart), true
		}
		held, why, err := t.v2.Applied(team, seatPart)
		if err != nil {
			why = err.Error()
		}
		if held {
			x.mark(markDone, fmt.Sprintf("session: seat %s held, its team's homeserver answered (%.1f s)", seatPart, x.elapsed(start)))
			return "", false
		}
		if x.Now().Sub(start) >= x.Waits.Apply {
			return fmt.Sprintf("seat %s not joined after %s: %s", seatPart, seconds(x.Waits.Apply), why), false
		}
		x.Sleep(x.Waits.Poll)
	}
}

// putBackV2 undoes an add whose seat was not held: the record, the generation without the seat,
// then the seat released (as a leave, which waits for the keeper to let it go). Each is tried
// whether or not the one before it could be.
func (x *Hot) putBackV2(ctx context.Context, t *target, before []state.DesiredSeat, team string, ended bool) {
	errs := []error{x.writeRecord(t, v1Seats(before), "restored")}
	if err := t.v2.Put(before); err != nil {
		x.step(markFailed, stepMembership, err.Error())
		errs = append(errs, err)
	} else {
		x.step(markDone, stepMembership, fmt.Sprintf(withNote, fmt.Sprintf(generationWritten, t.v2.Desired().Generation), "restored"))
	}
	released, err := t.v2.Release(ctx, team)
	switch {
	case err != nil:
		x.mark(markFailed, "seat: "+err.Error())
		errs = append(errs, err)
	case !released:
		x.mark(markSkip, "seat: "+notHeld(team, t.session))
	}
	if errors.Join(errs...) != nil {
		next := "run the same command again, or remove the team from the session"
		if ended {
			next = "the session's next launch replays its record, and the seat sweep releases the seat"
		}
		x.say("The record, the membership or the seat could not be put back (above): " + next + ".")
	}
}

func (x *Hot) restoreRecordV2(t *target, before []state.DesiredSeat) {
	if x.writeRecord(t, v1Seats(before), "restored") != nil {
		x.say("The record could not be restored (above): run the same command again, or remove the team from the session.")
	}
}

// removeV2 is H23 for a v2 session: the record, the next generation without the seat and with a
// released farewell (the member posts its own goodbye and stays in the team, A 7.4), then the
// seat released once the keeper lets it go.
func (x *Hot) removeV2(ctx context.Context, t *target, r request) term.ExitCode {
	return x.removeSeatV2(ctx, t, r).code
}

// removal is how a v2 remove ended: its exit code, and whether the session is out of the team (its
// generation without the seat is written), so a failure after that is not finished by running the
// remove again.
type removal struct {
	code term.ExitCode
	left bool
}

// removeSeatV2 is removeV2, with how far it got.
func (x *Hot) removeSeatV2(ctx context.Context, t *target, r request) removal {
	before := t.v2.Desired().Seats
	i := slices.IndexFunc(before, func(s state.DesiredSeat) bool { return s.Team.String() == r.team })
	if i < 0 {
		x.mark(markSkip, "team "+r.team+": "+t.session+" is not in it")
		x.say("Nothing to do: " + t.session + " is not in " + r.team + ".")
		return removal{code: term.ExitOK}
	}
	seatPart := before[i].Seat
	question := fmt.Sprintf("Remove %s from %s (seat %s)? Its member says goodbye and stays in the team.", t.session, r.team, seatPart)
	if r.park {
		question = fmt.Sprintf("Remove %s from %s (seat %s) and park its member? Parking revokes the member's token (its account is kept; "+
			"teamchat-admin member return brings it back).", t.session, r.team, seatPart)
	}
	if code, proceed := x.confirm(ctx, question, r.yes); !proceed {
		return removal{code: code}
	}
	if err := x.writeRecord(t, v1Seats(slices.Delete(slices.Clone(before), i, i+1)), ""); err != nil {
		return removal{code: term.ExitFailure}
	}
	if _, err := t.v2.Leave(r.team); err != nil {
		x.step(markFailed, stepMembership, err.Error())
		x.restoreRecordV2(t, before)
		return removal{code: term.ExitFailure}
	}
	x.step(markDone, stepMembership, fmt.Sprintf(withNote, fmt.Sprintf(generationWritten, t.v2.Desired().Generation), "farewell "+r.team+"/"+seatPart))
	released, err := t.v2.Release(ctx, r.team)
	if err != nil {
		x.mark(markFailed, "session: seat "+seatPart+" not released: "+err.Error()+
			"; the seat sweep releases it once the session's keeper lets it go")
		return removal{code: seatCode(err), left: true}
	}
	if !released {
		x.mark(markSkip, "session: seat "+seatPart+": "+notHeld(r.team, t.session))
		x.say("Removed. " + t.session + " is no longer in " + r.team + ".")
		return removal{code: term.ExitOK, left: true}
	}
	x.step(markDone, stepSession, "seat "+seatPart+" released")
	x.say("Removed. " + t.session + " is no longer in " + r.team + "; seat " + seatPart + " is free.")
	return removal{code: term.ExitOK, left: true}
}

// notHeld says a release found no seat of team held for the session in the seat store.
func notHeld(team, session string) string {
	return "the seat store holds no seat of " + team + " for " + session + ", so none was released"
}

// seatCode is the exit of a seat store refusal: 75 for a seat held or the store busy, 1 otherwise.
func seatCode(err error) term.ExitCode {
	if errors.Is(err, seat.ErrHeld) || errors.Is(err, seat.ErrBusy) {
		return exitBusy
	}
	return term.ExitFailure
}

// v1Seats is seats as the session record's --teams names them.
func v1Seats(seats []state.DesiredSeat) []membership.Seat {
	out := make([]membership.Seat, 0, len(seats))
	for _, s := range seats {
		out = append(out, membership.Seat{Team: s.Team.String(), Seat: s.Seat})
	}
	return out
}
