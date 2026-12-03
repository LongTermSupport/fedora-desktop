package teamsync

import "github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"

// budgeted is whether B 2.7.3's delivery budget counts v: an agent's PEER, PING or NOTICE.
// HUMAN, TIMEOUT, the admin's and carried items are never held back (15b, 15c).
func budgeted(v proto.Verdict) bool {
	switch v.Class {
	case proto.SenderCoordinator, proto.SenderWorker, proto.SenderProbe:
	case proto.SenderNone, proto.SenderAdmin, proto.SenderHuman:
		return false
	}
	return !v.Carried && (v.Kind == proto.KindPeer || v.Kind == proto.KindPing || v.Kind == proto.KindNotice)
}

// admitted is v after the delivery budget, and its budget slot. Past the receive window or the
// budget an item is held (Plan 00267 C4): its receive slot was reserved when judged, its budget
// slot is reserved here. A budget slot past the hold's bound is refused, and a Deliver becomes a
// drop, bounced as the receive window's is; any other verdict passes unchanged.
func (s *sess) admitted(j *judged, v proto.Verdict) (proto.Verdict, int64) {
	if v.Outcome != proto.Deliver {
		return v, j.now
	}
	at, refusal := s.admit(j, v)
	if refusal != "" {
		v.Outcome, v.Reason = proto.Drop, refusal
	}
	return v, at
}

// admit is the delivery budget applied as v would enter pending: deliver_per_sender items per
// (team, sender) per DeliveryWindowMs. It is when the item may be shown: the budget window's next
// free slot for an item over it, which enters pending held until then (Plan 00267 C4). The hold
// is bounded as the receive window's is (proto.HoldBy): a slot past the bound is refused and not
// recorded in the budget window (the receive slot judging gave it stays taken), and the refusal
// is the drop reason, `rate` or `expired`; "" when admitted.
// The window lives in memory only, so a link restart resets it.
func (s *sess) admit(j *judged, v proto.Verdict) (int64, string) {
	if !budgeted(v) {
		return j.now, ""
	}
	key := proto.DeliveryKey(s.a.Team, v.Event.Sender)
	by, deadline := proto.HoldBy(v.Content, v.Event.OriginTs, j.now, s.roster.Limits)
	at, ok := j.budget.ReserveBy(key, s.roster.Limits.DeliverPerSender, proto.DeliveryWindowMs, j.now, by)
	if !ok {
		return 0, proto.HoldRefusal(deadline)
	}
	return at, ""
}
