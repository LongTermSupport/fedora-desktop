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

// A drop's bounce, as dropped shows it: the bounced receipt to its sender is still owed, or it
// was posted.
const (
	bounceOwed   = "owed"
	bouncePosted = "posted"
)

const (
	msgDroppedForm    exits.Template = "dropped takes --since or --redeliver, not both; teamchat help dropped shows its forms"
	msgDroppedUnknown exits.Template = "team {}'s drop ledger holds no item {}; teamchat dropped lists what it holds (a week of drops)"
	msgDroppedGone    exits.Template = "the item {} can no longer be fetched from team {}'s homeserver, so it cannot be redelivered; ask its sender to send it again"
	msgDroppedRefused exits.Template = "the item {} still fails its check ({}) on a fresh fetch, and the trust checks are never bypassed; it stays dropped, so ask its sender to send it again"
	msgDroppedPending exits.Template = "the item {} is already pending in team {}; recv shows it"
)

// dropped is `teamchat dropped` (Plan 00267 C6): the drop ledger of each held team (or the
// flag's), --since the last SinceS seconds; or --redeliver, one item fetched again.
func (e *Engine) dropped(ctx context.Context, a wire.DroppedArgs, out RecordWriter) wire.Done {
	if a.SinceS != nil && a.Redeliver != nil {
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgDroppedForm))
	}
	if a.Redeliver != nil {
		return e.redeliver(ctx, a.Team, *a.Redeliver, out)
	}
	sinceMS := int64(0)
	var recs []records.Record
	found := false
	if err := e.do(ctx, func() {
		now := e.cfg.Clock.WallMS()
		if a.SinceS != nil {
			sinceMS = now - *a.SinceS*1000
		}
		for _, id := range e.order() {
			h := e.teams[id]
			if h.removed || a.Team != nil && *a.Team != id {
				continue
			}
			found = true
			if h.store != nil {
				recs = append(recs, droppedRecords(id, h.store, sinceMS)...)
			}
		}
	}); err != nil {
		return internal(err)
	}
	if a.Team != nil && !found {
		return notHeld(*a.Team)
	}
	return writeRecords(out, recs...)
}

// droppedRecords are s's drop ledger entries dropped at or after sinceMS, oldest first.
func droppedRecords(t paths.TeamID, s *state.Store, sinceMS int64) []records.Record {
	n := namer{server: paths.ServerName(t)}
	var out []records.Record
	for _, d := range s.Dropped {
		if d.AtMS < sinceMS {
			continue
		}
		b := bouncePosted
		if slices.ContainsFunc(s.Owed, func(o state.Owed) bool { return o.Of == d.ID && o.State == proto.ReceiptBounced }) {
			b = bounceOwed
		}
		out = append(out, records.Dropped{Team: t, ID: d.ID, Room: d.Room, From: n.from(d.From), SentMS: d.SentMS, AtMS: d.AtMS, Reason: d.Reason, Bounce: b})
	}
	return out
}

// redeliver fetches the dropped item id again (C6): judged afresh on replay, so stale, rate and
// budget never refuse it, but the trust rules (sender, schema, provenance) do. A Deliver is added
// to pending with its verdict, off the ledger, and the floors kept below it, in one store write;
// its delivery's receipt then supersedes the bounce, being later.
func (e *Engine) redeliver(ctx context.Context, flag *paths.TeamID, id string, out RecordWriter) wire.Done {
	t, tm, err := e.single(ctx, flag, id)
	if err != nil {
		return doneOf(err)
	}
	var (
		d  state.Dropped
		ok bool
	)
	if err := e.do(ctx, func() {
		if h := e.teams[t]; h != nil && h.store != nil {
			i := slices.IndexFunc(h.store.Dropped, func(x state.Dropped) bool { return x.ID == id })
			if ok = i >= 0; ok {
				d = h.store.Dropped[i]
			}
		}
	}); err != nil {
		return internal(err)
	}
	if !ok {
		return doneOf(exits.New(exits.CodeNotFound, &t, msgDroppedUnknown, exits.Team(t), exits.Name(id)))
	}
	v, err := tm.Refetch(ctx, d.Room, id)
	switch {
	case errors.Is(err, team.ErrItemGone):
		return doneOf(exits.New(exits.CodeNotFound, &t, msgDroppedGone, exits.Name(id), exits.Team(t)))
	case err != nil:
		return teamDone(t, err)
	}
	kind, known := itemKinds[v.Kind]
	if v.Outcome != proto.Deliver || !known {
		reason := v.Reason
		if reason == "" {
			reason = "not an item to deliver"
		}
		return doneOf(exits.New(exits.CodeUntrusted, &t, msgDroppedRefused, exits.Name(id), exits.Words(reason)))
	}
	p := state.Pending{ID: id, Room: d.Room, Item: kind, SentMS: d.SentMS, From: d.From, Late: v.Late}
	if kind == records.KindPing {
		p.Verb = new(v.Content.Ping.Verb)
	}
	if done := e.addRedelivered(ctx, t, p, v); done.Error != nil {
		return done
	}
	n := namer{server: paths.ServerName(t)}
	return writeRecords(out, records.Pending{Team: t, ID: id, From: n.from(p.From), Item: kind, SentMS: p.SentMS})
}

// itemKinds are the item kinds a dropped item can be redelivered as: those owed a bounce.
var itemKinds = map[string]string{
	proto.KindHuman: records.KindHuman,
	proto.KindPeer:  records.KindPeer,
	proto.KindPing:  records.KindPing,
}

// addRedelivered is p added to t's pending with its verdict in memory, off the drop ledger, the
// floors kept below it; then the delivery woken.
func (e *Engine) addRedelivered(ctx context.Context, t paths.TeamID, p state.Pending, v proto.Verdict) wire.Done {
	var out error
	err := e.do(ctx, func() {
		out = e.changeLocked(t, func(_ *held, s *state.Store) (bool, error) {
			if slices.ContainsFunc(s.Pending, func(x state.Pending) bool { return x.ID == p.ID }) {
				return false, exits.New(exits.CodeDuplicate, &t, msgDroppedPending, exits.Name(p.ID), exits.Team(t))
			}
			if err := s.AddPending(p); err != nil {
				return false, err
			}
			s.Dropped = slices.DeleteFunc(s.Dropped, func(x state.Dropped) bool { return x.ID == p.ID })
			ownedFloors(s)
			return true, nil
		})
		// The verdict is kept in memory only once the store holds the item.
		if h := e.teams[t]; out == nil && h != nil {
			h.content[p.ID] = v
			e.wake()
		}
	})
	if err != nil {
		return internal(err)
	}
	if out != nil {
		return doneOf(out)
	}
	return wire.Done{}
}
