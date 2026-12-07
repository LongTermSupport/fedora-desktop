package picker

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/deactivated"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seats"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// v1Refused are the actions that would start or join an agent-bus (v1) team, or build one, each
// refused on a v1 row by what it would do (Plan 00282, the deactivation). Take-down, shutdown,
// wind-down, settings, Element and the seats' own actions stay.
var v1Refused = map[string]string{
	actNew:      "a new session on an agent-bus team",
	actLxc:      "adding an LXC container's agent to an agent-bus team",
	actStartLxc: "starting an LXC member's session on an agent-bus team",
	actUpdate:   "updating and building the agent-bus teams (play-agent-bus.yml)",
	actRestart:  "restarting an agent-bus team's sessions",
	// Saving settings applies the team, which runs play-agent-bus.yml.
	actSettings: "changing an agent-bus team's settings (saving applies the team)",
}

// do is one action on row, chosen from the menu Enter on the row opens.
func (r *run) do(ctx context.Context, id string, row board.Row) (flow.Result, error) {
	if what, refused := v1Refused[id]; refused && !row.V2 {
		return r.p.Kit.Refuse(ctx, deactivated.Refusal(what).Error()+".")
	}
	switch id {
	case actNew:
		return r.p.Seats.NewSession(ctx, r.snap, row.Team)
	case actRestore:
		return r.p.Seats.ToggleRestore(ctx, r.snap, row)
	case actRemove, actPark:
		if row.V2 && row.Kind == board.KindTeam {
			return r.v2Wizard(ctx, "ccy-teams remove "+row.Team, func() term.ExitCode { return r.p.V2Wizards.Remove(ctx, row.Team) })
		}
		if row.V2 {
			return r.removeV2Seat(ctx, row, id == actPark)
		}
		return r.p.Seats.RemoveOrPark(ctx, r.snap, row)
	case actElement:
		if row.V2 {
			return r.p.Login.OpenV2Team(ctx, row.Team)
		}
		return r.p.Login.OpenTeam(ctx, r.snap, row.Team)
	case actPassword:
		if row.V2 {
			return r.v2Password(ctx, row)
		}
		return r.p.Login.PasswordRow(ctx, r.snap, row)
	case actDevices:
		return r.v2Devices(ctx, row)
	case actHelp:
		r.p.showHelp(ctx)
		return flow.Done, nil
	case actAttach:
		if row.V2 {
			if why := r.v2RemoveRefusal(row); why != "" {
				return r.p.Kit.Refuse(ctx, row.Record+" is not running in ccy's tmux as the seat's session, so there is nothing to attach.")
			}
			return r.p.Seats.AttachSession(ctx, r.snap, row.Record)
		}
		return r.p.Seats.AttachSeat(ctx, r.snap, row)
	case actCoordinator, actDemote:
		return r.p.Seats.ToggleCoordinator(ctx, r.snap, row)
	case actLxc:
		if row.V2 {
			return r.v2Wizard(ctx, "ccy-teams lxc-add "+row.Team, func() term.ExitCode { return r.p.V2Wizards.LXCAdd(ctx, row.Team) })
		}
		return r.addLxc(ctx, row.Team)
	case actStartLxc:
		return r.p.LxcSession.Start(ctx, row)
	case actAddRunning:
		return r.addRunningTo(ctx, row.Team)
	case actAddThis:
		return r.addThisSession(ctx, row)
	case actAddToSeat:
		return r.addToSeat(ctx, row)
	}
	return r.doTeam(ctx, id, row)
}

// doTeam is one of a team row's own actions.
func (r *run) doTeam(ctx context.Context, id string, row board.Row) (flow.Result, error) {
	switch id {
	case actElementAll:
		// Unlike opening one team, this can name several teams with no profile, so it waits
		// for Enter before the list is redrawn over what it said.
		res, err := r.p.Login.OpenEveryTeam(ctx, r.snap)
		if err == nil {
			r.p.Kit.BackToList(ctx)
		}
		return res, err
	case actUpdate:
		return r.updateAll(ctx)
	case actShutdown:
		return r.p.Shutdown.Offer(ctx, row.Team)
	case actRestart:
		return r.p.Restart.Offer(ctx, row.Team)
	case actWindDown:
		return r.p.WindDown.Offer(ctx, row.Team)
	case actSettings:
		if row.V2 {
			return r.v2Wizard(ctx, "ccy-teams settings "+row.Team, func() term.ExitCode { return r.p.V2Wizards.Settings(ctx, row.Team) })
		}
		return r.p.Settings.Edit(ctx, row.Team, seats.SnapshotRunning(r.snap))
	case actAskDescription, actAskLimit:
		return r.askAgainOf(ctx, id, row.Team)
	}
	// Every ID comes from a menu line actionsFor built, so an unknown one is a defect here.
	return flow.Done, fmt.Errorf("picker: no action %q on the row", id)
}

// removeV2Seat is `session remove` of the session that holds a v2 seat, from the seat's team, with
// --park when its member is to be parked too; the command asks its own question. A session that
// is not running is refused by name: the command changes a running session only.
func (r *run) removeV2Seat(ctx context.Context, row board.Row, park bool) (flow.Result, error) {
	if why := r.v2RemoveRefusal(row); why != "" {
		return r.p.Kit.Refuse(ctx, row.Record+" is not running in ccy's tmux, and a seat is taken out of a team only while its session runs. "+
			"Start the session again, then remove the seat.")
	}
	args := []string{"remove", row.Record, row.Team}
	if park {
		args = append(args, "--park")
	}
	return r.session(ctx, args)
}

// updateAll brings every team that is out of date or not built up to what is declared.
func (r *run) updateAll(ctx context.Context) (flow.Result, error) {
	if err := r.p.Kit.InPicker("ccy-teams apply --all", r.p.Ops.Apply(ctx, []string{ops.FlagAll})); err != nil {
		return flow.Done, err
	}
	r.p.Kit.BackToList(ctx)
	return flow.Done, nil
}

// addLxc is the menu's Add an LXC container's agent: the questions, the entry and the apply of
// ccy-teams lxc-add, for the row's team, then back to the list.
func (r *run) addLxc(ctx context.Context, team string) (flow.Result, error) {
	if err := r.p.Kit.InPicker("ccy-teams lxc-add "+team, r.p.Lxc.Run(ctx, []string{team})); err != nil {
		return flow.Done, err
	}
	r.p.Kit.BackToList(ctx)
	return flow.Done, nil
}

// v2Wizard runs one of a v2 team's wizards from its menu, then goes back to the list: each ends
// by saying what to run next, so the list waits for it to be read.
func (r *run) v2Wizard(ctx context.Context, label string, run func() term.ExitCode) (flow.Result, error) {
	if r.p.V2Wizards == nil {
		return r.p.Kit.Refuse(ctx, label+" is not wired in this build.")
	}
	if err := r.p.Kit.InPicker(label, run()); err != nil {
		return flow.Done, err
	}
	r.p.Kit.BackToList(ctx)
	return flow.Done, nil
}
