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

// budget is the delivery budget applied as v enters pending: deliver_per_sender items per
// (team, sender) per DeliveryWindowMs. An item over it is held until the window's next free
// time (Plan 00267 C4), held for the budget unless rule 10 already holds it later, and is one
// more in the batch's HeldBack for its sender (n3e-D1), which heldBack says. Its time is no
// later than proto.HoldBound; past that, dropped is the reason it is dropped instead. The
// window lives in memory only, so a link restart resets it.
func (s *sess) budget(j *judged, v *proto.Verdict) (dropped string, heldBack bool) {
	if !budgeted(*v) {
		return "", false
	}
	key := proto.DeliveryKey(s.a.Team, v.Event.Sender)
	latest, reason := proto.HoldBound(*v, s.roster.Limits, j.now)
	at, ok := j.budget.SlotBy(key, s.roster.Limits.DeliverPerSender, proto.DeliveryWindowMs, j.now, latest)
	if !ok {
		return reason, false
	}
	if at <= j.now {
		return "", false
	}
	if at > v.NotBefore {
		// A forge hold keeps its reason (Plan 00267 Task 3.2): the item is rechecked, later.
		v.NotBefore = at
		if !proto.ForgeHeld(v.HeldWhy) {
			v.HeldWhy = proto.ReasonBudget
		}
	}
	if j.batch.HeldBack == nil {
		j.batch.HeldBack = map[string]int64{}
	}
	j.batch.HeldBack[v.Event.Sender]++
	return "", true
}
