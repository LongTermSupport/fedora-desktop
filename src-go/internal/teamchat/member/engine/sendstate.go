package engine

import (
	"context"
	"errors"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

const msgSendStateForm exits.Template = "status takes an event id or --all-open, never both; teamchat help status"

// sendState is status <event-id> and status --all-open (Plan 00267 Task 5.1, C5): the id's send
// asked of the one team it resolves to, else of each held team in turn; --all-open asked of the team --team names, else of every
// held team, in the teams' order.
func (e *Engine) sendState(ctx context.Context, a wire.SendStateArgs, out RecordWriter) wire.Done {
	if (a.ID != nil) == a.AllOpen {
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgSendStateForm))
	}
	if a.ID != nil {
		t, tm, err := e.single(ctx, a.Team, *a.ID)
		if xe := (*exits.Error)(nil); a.Team == nil && errors.As(err, &xe) && xe.Code == exits.CodeAmbiguousTeam {
			return e.sendStateOfAnyTeam(ctx, *a.ID, out)
		}
		if err != nil {
			return doneOf(err)
		}
		ss, err := tm.SendStates(ctx, a.ID)
		if err != nil {
			return teamDone(t, err)
		}
		return writeDone(out, sendRecords(ss))
	}
	teams, err := e.openTeams(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	var recs []records.Record
	for _, ht := range teams {
		ss, err := ht.team.SendStates(ctx, nil)
		if err != nil {
			return teamDone(ht.id, err)
		}
		recs = append(recs, sendRecords(ss)...)
	}
	return writeDone(out, recs)
}

// sendStateOfAnyTeam is status <event-id> with several teams held and no --team. An own send is
// in no store, so each held team is asked in order and the first whose main room holds the id as
// this member's send answers. A team refusing it as not found or not this member's (teamsync's
// only usage refusal here) is passed; any other failure is the answer.
func (e *Engine) sendStateOfAnyTeam(ctx context.Context, id string, out RecordWriter) wire.Done {
	teams, err := e.openTeams(ctx, nil)
	if err != nil {
		return doneOf(err)
	}
	for _, ht := range teams {
		ss, err := ht.team.SendStates(ctx, &id)
		if xe := (*exits.Error)(nil); errors.As(err, &xe) && (xe.Code == exits.CodeNotFound || xe.Code == exits.CodeUsage) {
			continue
		}
		if err != nil {
			return teamDone(ht.id, err)
		}
		return writeDone(out, sendRecords(ss))
	}
	return doneOf(exits.New(exits.CodeNotFound, nil, msgNoTeamSent, exits.Name(id)))
}

const msgNoTeamSent exits.Template = "event {} is not a send of yours in the main room of any team this session holds; status <event-id> takes one of your own sends (--team names its team)"

type heldTeam struct {
	id   paths.TeamID
	team team.Team
}

// openTeams is --all-open's teams: the one only names, else every held team whose goroutine
// runs.
func (e *Engine) openTeams(ctx context.Context, only *paths.TeamID) ([]heldTeam, error) {
	if only != nil {
		t, tm, err := e.single(ctx, only, "")
		if err != nil {
			return nil, err
		}
		return []heldTeam{{t, tm}}, nil
	}
	var teams []heldTeam
	if err := e.do(ctx, func() {
		for _, id := range e.order() {
			if h := e.teams[id]; !h.removed && h.team != nil {
				teams = append(teams, heldTeam{id, h.team})
			}
		}
	}); err != nil {
		return nil, err
	}
	return teams, nil
}

func sendRecords(ss []records.SendState) []records.Record {
	recs := make([]records.Record, 0, len(ss))
	for _, s := range ss {
		recs = append(recs, s)
	}
	return recs
}
