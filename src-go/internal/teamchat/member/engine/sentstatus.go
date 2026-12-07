package engine

import (
	"context"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

const (
	msgSentForm    exits.Template = "status takes a send's <event-id> or --all-open, not both; teamchat help status shows its forms"
	msgSentUnknown exits.Template = "this member tracks no send {} in team {}; teamchat history shows its sends, and only a say or ping to members is tracked"
	msgSentNoRoom  exits.Template = "team {}'s meta room, where receipts are posted, is not joined yet, so none can be read; run status, and ask again once its meta room shows joined, or ask a human to run the team's apply if it shows absent"
	msgSentPartial exits.Template = "the open sends were read for some teams only; read the team-failed records"
)

// sentStatus is `status <event-id>` and `status --all-open` (Plan 00267 C5): the receipts of
// this member's own sends, read from the reports room and kept in the sent list, one record per
// addressee; the rows shown are marked fetched.
func (e *Engine) sentStatus(ctx context.Context, a wire.SentArgs, out RecordWriter) wire.Done {
	if (a.ID != nil) == a.AllOpen {
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgSentForm))
	}
	if a.ID != nil {
		return e.sentOne(ctx, a.Team, *a.ID, out)
	}
	return e.allOpen(ctx, a.Team, out)
}

// sentOne is one send's receipts, in the team that sent it.
func (e *Engine) sentOne(ctx context.Context, flag *paths.TeamID, id string, out RecordWriter) wire.Done {
	t, tm, err := e.single(ctx, flag, id)
	if err != nil {
		return doneOf(err)
	}
	recs, err := e.teamSent(ctx, t, tm, func(s *state.Store) []string {
		if len(s.SentOf(id)) == 0 {
			return nil
		}
		return []string{id}
	})
	switch {
	case err != nil:
		return teamDone(t, err)
	case len(recs) == 0:
		return doneOf(exits.New(exits.CodeNotFound, &t, msgSentUnknown, exits.Name(id), exits.Team(t)))
	}
	return writeRecords(out, recs...)
}

// allOpen is every open send's receipts, each held team's (or the flag's) in turn; a team that
// fails is its team-failed record.
func (e *Engine) allOpen(ctx context.Context, flag *paths.TeamID, out RecordWriter) wire.Done {
	type heldTeam struct {
		id paths.TeamID
		tm team.Team
	}
	var teams []heldTeam
	if err := e.do(ctx, func() {
		for _, id := range e.order() {
			if h := e.teams[id]; !h.removed && (flag == nil || *flag == id) {
				teams = append(teams, heldTeam{id, h.team})
			}
		}
	}); err != nil {
		return internal(err)
	}
	if flag != nil && len(teams) == 0 {
		return notHeld(*flag)
	}
	var (
		recs   []records.Record
		failed []error
	)
	for _, h := range teams {
		rs, err := e.teamSent(ctx, h.id, h.tm, openIDs)
		if err != nil {
			failed = append(failed, err)
			recs = append(recs, records.TeamFailedOf(h.id, err))
			continue
		}
		recs = append(recs, rs...)
	}
	switch {
	case len(failed) > 0 && len(failed) == len(teams):
		return doneOf(failed[0])
	case len(failed) > 0:
		if d := writeRecords(out, recs...); d.Error != nil {
			return d
		}
		return doneOf(exits.New(exits.CodePartial, nil, msgSentPartial))
	}
	return writeRecords(out, recs...)
}

// openIDs are the items of s's open rows, oldest first, each once.
func openIDs(s *state.Store) []string {
	var ids []string
	for _, r := range s.OpenSent() {
		if !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// teamSent is team t's receipt records of the items pick chooses from its store: the reports
// room read from the oldest of them on, the receipts heard, and the chosen rows marked fetched,
// in one store write; none when pick chooses none.
func (e *Engine) teamSent(ctx context.Context, t paths.TeamID, tm team.Team, pick func(*state.Store) []string) ([]records.Record, error) {
	var (
		ids   []string
		since int64
	)
	if err := e.do(ctx, func() {
		h := e.teams[t]
		if h == nil || h.removed || h.store == nil {
			return
		}
		ids = pick(h.store)
		for _, r := range h.store.Sent {
			if slices.Contains(ids, r.ID) && (since == 0 || r.AtMS < since) {
				since = r.AtMS
			}
		}
	}); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if tm == nil {
		return nil, exits.New(exits.CodeInternal, &t, msgNoTeamNow, exits.Team(t))
	}
	if tm.MetaRoom().State != team.ReportsJoined {
		return nil, exits.New(exits.CodeNotReady, &t, msgSentNoRoom, exits.Team(t))
	}
	hs, err := tm.ReadReceipts(ctx, since)
	if err != nil {
		return nil, err
	}
	var rows []state.Sent
	if err := e.change(ctx, t, func(_ *held, s *state.Store) (bool, error) {
		changed := hear(s, hs)
		rows = nil
		for _, id := range ids {
			rows = append(rows, s.SentOf(id)...)
			changed = s.MarkFetched(id) || changed
		}
		return changed, nil
	}); err != nil {
		return nil, err
	}
	return receiptRecords(t, rows, tm.Kits()), nil
}

// receiptRecords are rows as receipt records, with each addressee's kit (C7).
func receiptRecords(t paths.TeamID, rows []state.Sent, kits map[string]int64) []records.Record {
	server := paths.ServerName(t)
	out := make([]records.Record, 0, len(rows))
	for _, r := range rows {
		to := r.To
		if hd, ok := proto.AgentHandle(r.To, server); ok {
			to = hd.String()
		}
		rec := records.Receipt{Team: t, ID: r.ID, To: to, SentMS: r.AtMS, State: records.ReceiptNone, Confirmable: true}
		if kit, seen := kits[r.To]; seen {
			rec.Kit = &kit
		}
		if r.State != "" {
			rec.State, rec.AtMS = r.State, &r.StateMS
			if r.Reason != "" {
				rec.Reason = &r.Reason
			}
		} else if rec.Kit != nil && *rec.Kit == 0 {
			rec.Confirmable = false
		}
		out = append(out, rec)
	}
	return out
}
