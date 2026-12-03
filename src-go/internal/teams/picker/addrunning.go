package picker

import (
	"context"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// The three ways into an add from the teams list (Plan 00203 SPEC-team-add-and-restart.md A1-A15):
// a team's own menu, which asks which running session; a running member's row, whose session is
// known; and a seat row with no running session, whose team and seat are known. Each goes on
// through the Running sessions view's own questions, those already answered left out.
const (
	actAddRunning = "add-running"
	actAddThis    = "add-this"
	actAddToSeat  = "add-to-seat"
)

// addRunningCrumb is the crumb of an add begun from a team's menu.
const addRunningCrumb = "Add a running session"

// addActions are the add lines of row's menu: on a team's row, adding a running session to it;
// on a seat row whose session runs, adding that session to another team; on a seat row of a
// known checkout whose session does not run, adding a running session to that seat.
func (r *run) addActions(row board.Row) []action {
	switch {
	case row.Kind == board.KindTeam:
		return []action{{actAddRunning, "Add a running session to " + row.Team, "add a running session to " + row.Team}}
	case !row.Kind.IsSession():
	case row.Record != "" && r.live(row.Record):
		return []action{{actAddThis, "Add this session to another team", "add its session to another team"}}
	case row.Dir != "-":
		return []action{{actAddToSeat, unavailable("Add a running session to this seat", r.seatTaken(row)), "add a running session to this seat"}}
	}
	return nil
}

// seatTaken is why the seat of row cannot take a running session, "" when it can: a live
// process holds it, which `session add` refuses (H22), read from the same pass. A stopped
// session's record that restores it is taken over instead (restoredBy).
func (r *run) seatTaken(row board.Row) string {
	if row.Held {
		return "another process holds it"
	}
	return ""
}

// restoredBy is the stopped session whose record starts it again after a reboot into the seat
// of row, "" for none: `session add` refuses that seat (H22) until the record's restore is off.
func (r *run) restoredBy(row board.Row) string {
	if row.Record == "" || r.live(row.Record) || !r.snap.SeatRestore[row.Dir+"|"+row.Member+"@"+row.Team] {
		return ""
	}
	return row.Record
}

// live is whether the tmux session name is running.
func (r *run) live(name string) bool {
	_, ok := r.snap.Live[name]
	return ok
}

// alreadyIn is why s cannot be added to the team of cell: it is in it.
func (r *run) alreadyIn(s hot.Session, cell hot.Cell) string {
	return s.Name + " is already in " + cell.Team + " as " + r.seatLabel(s.Checkout, cell) + ": one seat per team per session."
}

// onTeamchat is why a running teamchat (v2) session cannot take a seat of team, an agent-bus
// (v1) team (register R51).
func onTeamchat(s hot.Session, team string) string {
	return s.Name + " runs on teamchat (v2) teams, and " + team + " is an agent-bus (v1) team."
}

// cannotChange is why s cannot be added to any team while it runs.
func cannotChange(s hot.Session) string {
	return s.Name + " cannot be changed while it runs (" + s.State + ")"
}

// addRunningTo is the team menu's Add a running session: every running session, each that
// cannot join team refused with why; then the seat and the role, as the sessions view asks them.
func (r *run) addRunningTo(ctx context.Context, team string) (flow.Result, error) {
	h := flow.Here(team, addRunningCrumb)
	about := "team " + team
	if r.isV2Team(team) {
		return r.addRunningToV2(ctx, team, h, about)
	}
	refuse := func(s hot.Session) string {
		if cell, in := cellOf(s, team); in {
			return r.alreadyIn(s, cell)
		}
		if s.V2 {
			return onTeamchat(s, team)
		}
		if !s.Controllable {
			return cannotChange(s) + "."
		}
		return ""
	}
	s, res, ok, err := r.chooseRunning(ctx, team, team, h.AtStep(1, 3, "Session").About(about), refuse)
	if !ok {
		return res, err
	}
	return r.addSeatAndRole(ctx, s, team, h, about+" · session "+s.Name)
}

// isV2Team is whether team is a teamchat (v2) team.
func (r *run) isV2Team(team string) bool { return slices.Contains(r.snap.V2Teams, team) }

// onAgentBus is why a running agent-bus (v1) session cannot take a seat of team, a teamchat (v2)
// team.
func onAgentBus(s hot.Session, team string) string {
	return s.Name + " runs on agent-bus (v1) teams, and " + team + " is a teamchat (v2) team."
}

// alreadyInV2 is why s cannot be added to the v2 team of cell: it is in it.
func alreadyInV2(s hot.Session, cell hot.Cell) string {
	return s.Name + " is already in " + cell.Team + " as seat " + cell.Seat + ": one seat per team per session."
}

// addRunningToV2 is the v2 team menu's Add a running session: every running session, each that
// cannot join team refused with why, then `session add`, which takes the seat from the team's
// pool (no seat or role is asked: a role is set in ccy-teams once the member is in).
func (r *run) addRunningToV2(ctx context.Context, team string, h ui.Heading, about string) (flow.Result, error) {
	refuse := func(s hot.Session) string {
		switch cell, in := cellOf(s, team); {
		case in:
			return alreadyInV2(s, cell)
		case !s.V2:
			return onAgentBus(s, team)
		case !s.Controllable:
			return cannotChange(s) + "."
		}
		return ""
	}
	s, res, ok, err := r.chooseRunning(ctx, team, team, h.AtStep(1, 1, "Session").About(about), refuse)
	if !ok {
		return res, err
	}
	return r.session(ctx, []string{"add", s.Name, team})
}

// addToSeat is a seat row's Add a running session to this seat: the team and the seat are the
// row's, so only the session and the role are asked. A session is refused as addRunningTo
// refuses it, and also when it runs in another checkout or is of another kind than the seat,
// whose member belongs to one checkout and one kind (A12-A15). A seat a stopped session's
// record restores is taken over after a confirm (A16).
func (r *run) addToSeat(ctx context.Context, row board.Row) (flow.Result, error) {
	k := r.p.Kit
	team, seat := row.Team, "seat "+row.Member
	if why := r.seatTaken(row); why != "" {
		return k.Refuse(ctx, "Seat "+row.Member+" of "+team+" cannot take a running session: "+why+".")
	}
	old := r.restoredBy(row)
	steps := 2
	if old != "" {
		steps = 3
	}
	h := flow.Here(team, row.Crumb(), addRunningCrumb)
	about := "team " + team + " · " + seat
	refuse := func(s hot.Session) string {
		if cell, in := cellOf(s, team); in {
			return r.alreadyIn(s, cell)
		}
		switch {
		case s.V2:
			return onTeamchat(s, team)
		case s.Kind != string(row.Kind):
			return s.Name + " is a " + s.Kind + " session, and " + seat + " is a " + string(row.Kind) + " seat."
		case s.Checkout != row.Dir:
			return s.Name + " runs in " + k.Abbrev(s.Checkout) + ", and " + seat + " is a seat of " + k.Abbrev(row.Dir) + "."
		case !s.Controllable:
			return cannotChange(s) + "."
		}
		return ""
	}
	s, res, ok, err := r.chooseRunning(ctx, team, seat+" of "+team, h.AtStep(1, steps, "Session").About(about), refuse)
	if !ok {
		return res, err
	}
	fixed := option{value: row.Member, handle: row.Handle, exists: true}
	args, res, ok, err := r.addInRole(ctx, s, team, fixed, h.AtStep(2, steps, "Role"), "team "+team+" · session "+s.Name)
	if !ok {
		return res, err
	}
	if old == "" {
		return r.session(ctx, args)
	}
	where := seat + " of " + team
	return r.takeOver(ctx, old, s.Name, where, h.AtStep(3, 3, "Take over").About(where+" · session "+s.Name+" · "+old+" restarts into it"), args)
}

// takeOver is A16: the seat where is named by the stopped session old's record, which starts it
// again after a reboot, so `session add` would refuse it. After a confirm (default No) that
// names old, its restore is turned off, as the seat menu's Stop starting its session again
// after a reboot does, and the add runs. An add that does not finish turns it on again.
func (r *run) takeOver(ctx context.Context, old, name, where string, h ui.Heading, args []string) (flow.Result, error) {
	k := r.p.Kit
	yes, err := k.Confirm(ctx, h, old+" is set to restart into this seat after a reboot; attaching "+name+" stops that. "+
		old+" will not come back after a reboot, and "+name+" takes "+where+".", "take over "+where, false)
	if err != nil {
		return flow.Done, err
	}
	if !yes {
		return k.Note(ctx, "Nothing was changed: session "+old+" will still be started again after a reboot into "+where+".")
	}
	if err := r.p.Seats.SetRestore(old, false); err != nil {
		k.Term.PrintError(err.Error())
		return k.Note(ctx, "Nothing was changed.")
	}
	k.Tell("Session " + old + " will not be started again after a reboot.")
	code := r.p.Session.Run(ctx, args)
	if code != term.ExitOK {
		if err := r.p.Seats.SetRestore(old, true); err != nil {
			k.Term.PrintError("the add did not finish, and session " + old + "'s restore could not be turned on again: " + err.Error() +
				". Start its session again after a reboot, on the seat's menu, turns it on.")
		} else {
			k.Tell("The add did not finish, so session " + old + " will be started again after a reboot, as before.")
		}
	}
	return r.ran(ctx, args, code)
}

// chooseRunning is A3-A6 for an add to the place named by into (team, or a seat of it): the
// team refused first when nothing can join it, then every running session, each that refuse
// gives a reason for refused with it; with none that can be chosen nothing is asked.
func (r *run) chooseRunning(ctx context.Context, team, into string, h ui.Heading, refuse func(hot.Session) string) (hot.Session, flow.Result, bool, error) {
	k := r.p.Kit
	stop := func(res flow.Result, err error) (hot.Session, flow.Result, bool, error) {
		return hot.Session{}, res, false, err
	}
	if why := r.cannotBeJoined(team); why != "" {
		return stop(k.Refuse(ctx, why))
	}
	sessions, err := r.p.Session.Sessions(ctx)
	if err != nil {
		return stop(k.Refuse(ctx, "The running sessions cannot be listed: "+err.Error()+"."))
	}
	if len(sessions) == 0 {
		return stop(k.Note(ctx, "No session is running, so none can be added to "+into+". Start a ccy session in "+team+
			", or start one with ccy and add it here."))
	}
	opts := make([]option, len(sessions))
	eligible := 0
	for i, s := range sessions {
		opts[i] = option{line: r.sessionLine(s, sessions), value: s.Name, refused: refuse(s)}
		if opts[i].refused == "" {
			eligible++
		}
	}
	if eligible == 0 {
		why := make([]string, len(opts))
		for i, o := range opts {
			why[i] = "  " + strings.TrimSuffix(o.refused, ".")
		}
		return stop(k.Note(ctx, "No running session can be added to "+into+":\n"+strings.Join(why, "\n")))
	}
	chosen, res, ok, err := r.ask(ctx, h, "Add which running session to "+into+"?", opts)
	if !ok {
		return stop(res, err)
	}
	return sessions[chosen.at], flow.Done, true, nil
}

// addThisSession is a seat row's Add this session to another team: the sessions view's Add to a
// team for the session holding the seat.
func (r *run) addThisSession(ctx context.Context, row board.Row) (flow.Result, error) {
	k := r.p.Kit
	sessions, err := r.p.Session.Sessions(ctx)
	if err != nil {
		return k.Refuse(ctx, "The running sessions cannot be listed: "+err.Error()+".")
	}
	for _, s := range sessions {
		if s.Name != row.Record {
			continue
		}
		if !s.Controllable {
			return k.Refuse(ctx, cannotChange(s)+".")
		}
		return r.addToTeam(ctx, s)
	}
	return k.Refuse(ctx, row.Record+" is not among the running sessions ccy-teams can change: it has ended, or it was not started through ccy's tmux.")
}

// sessionLine is a running session as the team menu's add lists it: its name, its checkout and
// each team it is in, by the seat's full handle and the role it was told.
func (r *run) sessionLine(s hot.Session, all []hot.Session) string {
	width := 0
	for _, o := range all {
		width = max(width, len(o.Name))
	}
	in := make([]string, len(s.Teams))
	for i, c := range s.Teams {
		in[i] = "in " + c.Team + " as " + r.seatLabel(s.Checkout, c) + " (" + c.Role + ")"
	}
	teams := "in no team"
	if len(in) > 0 {
		teams = strings.Join(in, " · ")
	}
	checkout := s.Checkout
	if checkout != "-" {
		checkout = r.p.Kit.Abbrev(checkout)
	}
	return s.Name + strings.Repeat(" ", width-len(s.Name)) + "  " + checkout + "  " + teams + "  " + s.State
}
