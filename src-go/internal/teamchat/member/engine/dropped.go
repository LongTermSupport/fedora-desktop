package engine

import (
	"context"
	"errors"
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
	msgNoDrop      exits.Template = "event {} is not in this member's drop ledger; teamchat dropped lists it"
	msgDropGone    exits.Template = "event {} can no longer be fetched from the homeserver, so it cannot be delivered again"
	msgStillDrops  exits.Template = "event {} still fails its judgement ({}), so it stays dropped"
	msgDropPending exits.Template = "event {} is pending already"
)

// dropped is C6's verb (Plan 00267 Task 5.2): each held team's drop ledger, the drops recorded
// at or after --since, in the order they were recorded; or --redeliver's one event.
func (e *Engine) dropped(ctx context.Context, a wire.DroppedArgs, out RecordWriter) wire.Done {
	if a.Redeliver != nil {
		return e.redeliver(ctx, a.Team, *a.Redeliver, out)
	}
	var (
		recs  []records.Record
		found bool
	)
	if err := e.do(ctx, func() { recs, found = e.droppedSince(a.Team, a.SinceMS) }); err != nil {
		return internal(err)
	}
	if a.Team != nil && !found {
		return notHeld(*a.Team)
	}
	return writeDone(out, recs)
}

// droppedSince is the drops of the held teams (only, when it is not nil) recorded at or after
// since, on the state goroutine; false when only is not held.
func (e *Engine) droppedSince(only *paths.TeamID, since int64) ([]records.Record, bool) {
	var (
		recs  []records.Record
		found bool
	)
	for _, id := range e.order() {
		h := e.teams[id]
		if h.removed || only != nil && *only != id {
			continue
		}
		found = true
		if h.store == nil {
			continue
		}
		for _, d := range h.store.Drops {
			if d.AtMS >= since {
				recs = append(recs, droppedRecord(id, d, false))
			}
		}
	}
	return recs, found
}

// writeDone writes recs and flushes them: a verb's records and its done.
func writeDone(out RecordWriter, recs []records.Record) wire.Done {
	if err := writeAll(out, recs); err != nil {
		return internal(err)
	}
	if err := out.Flush(); err != nil {
		return internal(err)
	}
	return wire.Done{}
}

// droppedRecord is d of team t as dropped shows it, its sender a handle on the team's server.
func droppedRecord(t paths.TeamID, d state.Drop, redelivered bool) records.Dropped {
	from := d.From
	if local, ok := proto.Localpart(d.From, paths.ServerName(t)); ok {
		from = local
	}
	return records.Dropped{
		Team: t, ID: d.ID, Room: d.Room, From: from, SentMS: d.SentMS, Reason: d.Reason, AtMS: d.AtMS, Bounce: d.Bounce,
		Redelivered: redelivered,
	}
}

// redeliver is --redeliver (C6): the dropped event re-fetched and judged again as a restored
// item is, so the trust rules (sender, schema, provenance, the forge) still hold while stale,
// rate and the budget do not; one that passes is pending again, marked redelivered and late,
// and leaves the ledger in the same write. Its proof owes its sender a delivered receipt, which
// supersedes the bounce.
func (e *Engine) redeliver(ctx context.Context, flag *paths.TeamID, id string, out RecordWriter) wire.Done {
	t, tm, err := e.single(ctx, flag, id)
	if err != nil {
		return doneOf(err)
	}
	d, err := e.dropOf(ctx, t, id)
	if err != nil {
		return doneOf(err)
	}
	v, err := tm.Refetch(ctx, d.Room, id)
	switch {
	case errors.Is(err, team.ErrItemGone):
		return doneOf(exits.New(exits.CodeNotFound, &t, msgDropGone, exits.Name(id)))
	case err != nil:
		return teamDone(t, err)
	case v.Outcome != proto.Deliver:
		return doneOf(exits.New(exits.CodeUntrusted, &t, msgStillDrops, exits.Name(id), exits.Name(v.Reason)))
	}
	p := redelivered(t, d, v)
	err = e.change(ctx, t, func(h *held, s *state.Store) (bool, error) {
		i := slices.IndexFunc(s.Drops, func(x state.Drop) bool { return x.ID == id })
		switch {
		case i < 0:
			return false, exits.New(exits.CodeNotFound, &t, msgNoDrop, exits.Name(id))
		case slices.ContainsFunc(s.Pending, func(x state.Pending) bool { return x.ID == id }):
			return false, exits.New(exits.CodeUsage, &t, msgDropPending, exits.Name(id))
		}
		if err := s.AddPending(p); err != nil {
			return false, err
		}
		if s.Drops = slices.Delete(s.Drops, i, i+1); len(s.Drops) == 0 {
			s.Drops = nil
		}
		h.content[id] = v
		return true, nil
	})
	if err != nil {
		e.logf("team %s: %s was not redelivered: %v", t, id, err)
		return doneOf(err)
	}
	if err := e.do(ctx, e.wake); err != nil {
		return internal(err)
	}
	e.logf("team %s: %s redelivered at the member's word, dropped before for %s", t, id, d.Reason)
	return writeDone(out, []records.Record{droppedRecord(t, d, true)})
}

// dropOf is the drop of event id in t's ledger.
func (e *Engine) dropOf(ctx context.Context, t paths.TeamID, id string) (state.Drop, error) {
	var (
		d     state.Drop
		found bool
	)
	if err := e.do(ctx, func() {
		if h := e.teams[t]; h != nil && h.store != nil {
			if i := slices.IndexFunc(h.store.Drops, func(x state.Drop) bool { return x.ID == id }); i >= 0 {
				d, found = h.store.Drops[i], true
			}
		}
	}); err != nil {
		return state.Drop{}, err
	}
	if !found {
		return state.Drop{}, exits.New(exits.CodeNotFound, &t, msgNoDrop, exits.Name(id))
	}
	return d, nil
}

// redelivered is the pending item drop d of team t becomes when its re-fetch v delivers: the item a
// sync's verdict gives (its kind, ping verb, relay account and any forge hold), its sender and
// send time as the ledger kept them, marked late and redelivered.
func redelivered(t paths.TeamID, d state.Drop, v proto.Verdict) state.Pending {
	p := state.Pending{
		ID: d.ID, Room: d.Room, Item: records.ItemOf(v.Kind), SentMS: d.SentMS, From: d.From,
		NotBefore: v.NotBefore, HeldWhy: v.HeldWhy, Late: true, Redelivered: true,
	}
	if p.Item == records.KindPing {
		p.Verb = new(v.Content.Ping.Verb)
	}
	if r := v.Relayed; r != nil {
		if local, onServer := proto.Localpart(r.By, paths.ServerName(t)); onServer {
			p.RelayedBy, p.Q = local, r.Q
		}
	}
	return p
}
