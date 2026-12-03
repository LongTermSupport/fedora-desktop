package engine

import (
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// forgeRecheck settles a re-fetched item that was held for a forge recheck (Plan 00267 Task
// 3.2, design A) in its copy: the forge proves it, and the hold is cleared; it answers
// transiently before the deadline (teamsync held the verdict again), and the item is held to
// the new time; or it is a drop (disproved, or the deadline passed), and the item goes into the
// ledger with its reason, its sender bounced as a sync's drop is (C2). False for an item not
// held for the forge, and for one its room's floor covers, which the common rejudge settles.
func (e *Engine) forgeRecheck(h *held, id string, v proto.Verdict, n namer, c *copies) bool {
	i := slices.IndexFunc(h.store.Pending, func(p state.Pending) bool { return p.ID == id })
	if i < 0 || !h.store.Pending[i].ForgeHeld() {
		return false
	}
	if why, reason := e.rejudge(h, id, v); v.Outcome == proto.Deliver && why+reason != "" {
		return false
	}
	if v.Outcome != proto.Deliver && v.Outcome != proto.Drop {
		// An answer gone stale while held (Record, which settles silently) or an ignore is a
		// drop too, so a held item is never lost unseen.
		v.Outcome = proto.Drop
		if v.Reason == "" {
			v.Reason = proto.ReasonStale
		}
	}
	s := c.of(h)
	if s == nil {
		return true
	}
	j := slices.IndexFunc(s.Pending, func(p state.Pending) bool { return p.ID == id })
	if j < 0 {
		return true
	}
	p := &s.Pending[j]
	if v.Outcome == proto.Drop {
		e.forgeDrop(h, s, j, v, n, c)
		return true
	}
	h.content[id] = v
	if proto.ForgeHeld(v.HeldWhy) {
		p.NotBefore, p.HeldWhy = v.NotBefore, v.HeldWhy
		e.logf("team %s: held %s again for a forge recheck (%s), asked again at %d", h.id, id, v.HeldWhy, v.NotBefore)
		return true
	}
	p.NotBefore, p.HeldWhy, p.Late = 0, "", p.Late || v.Late
	e.logf("team %s: %s rechecked: the forge proves it", h.id, id)
	return true
}

// forgeDrop is the item at index i of copy s dropped at its forge recheck with v's reason: the
// drop in the ledger, and the bounce its sender is owed queued (withheld, as a batch's is, when
// the queue is full). A ledger that cannot take it keeps the item held, rechecked later.
func (e *Engine) forgeDrop(h *held, s *state.Store, i int, v proto.Verdict, n namer, c *copies) {
	left := s.Pending[i]
	now := e.cfg.Clock.WallMS()
	d := state.Drop{ID: left.ID, Room: left.Room, From: left.From, SentMS: left.SentMS, Reason: v.Reason, AtMS: now, Bounce: state.BounceNone}
	var bounces []state.Outgoing
	if n.verified {
		b, owed := proto.Bouncer{Self: s.UserID, Server: n.server, Roster: n.roster}.Bounce(v, left.Room, false)
		if owed {
			d.Bounce = state.BounceOwed
			bounces = append(bounces, state.Outgoing{Of: left.ID, To: b.To, State: proto.ReceiptBounced, Reason: b.Reason, AtMS: now})
		}
	}
	dw := &dropWriter{s: s, spill: true}
	if err := dw.add(d, bounces); err != nil {
		s.Pending[i].NotBefore = now + proto.ForgeRetryMinMs
		e.logf("team %s: %s stays held, its drop (%s) not recorded, rechecked again later: %v", h.id, left.ID, v.Reason, err)
		return
	}
	e.logWithheld(h.id, dw.withheld)
	s.Pending = slices.Delete(s.Pending, i, i+1)
	if floor, moved := raiseFloors(s, []state.Pending{left}); moved {
		c.raised[h.id] = floor
	}
	delete(h.content, left.ID)
	e.logf("team %s: dropped %s at its forge recheck: %s", h.id, left.ID, v.Reason)
}
