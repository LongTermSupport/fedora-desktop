package engine

import (
	"context"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

const msgSendStateForm exits.Template = "status takes an event id or --all-open, never both; teamchat help status"

// sendState is status <event-id> and status --all-open (Plan 00267 Task 5.1, C5): the id's send
// asked of the one team it resolves to; --all-open asked of the team --team names, else of every
// held team, in the teams' order.
func (e *Engine) sendState(ctx context.Context, a wire.SendStateArgs, out RecordWriter) wire.Done {
	if (a.ID != nil) == a.AllOpen {
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgSendStateForm))
	}
	if a.ID != nil {
		t, tm, err := e.single(ctx, a.Team, *a.ID)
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
