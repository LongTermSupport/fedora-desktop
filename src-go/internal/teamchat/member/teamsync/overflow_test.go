package teamsync

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 C4 ("never stall"): an agent item that owes no bounce (here one carrying a
// receipt, the loop guard) still has an overflow, a rate drop owing no bounce with none
// queued, so a full agent share drops it rather than refuse the batch.
func TestAnItemOwingNoBounceStillOverflows(t *testing.T) {
	w := newWorld(t)
	s := w.directSess(w.newTeam(), w.roster)
	receipt, err := proto.ReceiptContent(proto.Receipt{Of: w.agentText(me, "x", user(peer)), To: []string{user(me)}, State: proto.ReceiptBounced, Reason: proto.ReasonRate, At: 1})
	check(t, err)
	id := w.agentText(peer, "an id to carry", user(me))
	ev := proto.Event{ID: id, Sender: user(peer), OriginTs: 1, Content: receipt}
	v := proto.Verdict{Outcome: proto.Deliver, Kind: proto.KindPeer, Class: proto.SenderWorker, Event: ev}
	o := s.overflow(&judged{now: 5}, v, nil, proto.PurposeMain)
	if o == nil || o.Drop.ID != id || o.Drop.Reason != proto.ReasonRate || o.Drop.Bounce != state.BounceNone || o.Bounce != nil {
		t.Fatalf("overflow %+v; want a rate drop owing no bounce, none queued", o)
	}
	// The admin is never bounced (software, raised as a fault instead): its notice the same.
	adminEv := proto.Event{ID: id, Sender: proto.AdminID(server), OriginTs: 1, Content: proto.Obj()}
	notice := proto.Verdict{Outcome: proto.Deliver, Kind: proto.KindNotice, Class: proto.SenderAdmin, Event: adminEv}
	if o := s.overflow(&judged{now: 5}, notice, nil, proto.PurposeMain); o == nil || o.Drop.Bounce != state.BounceNone || o.Bounce != nil {
		t.Fatalf("the admin's notice's overflow %+v; want a rate drop owing no bounce", o)
	}
}
