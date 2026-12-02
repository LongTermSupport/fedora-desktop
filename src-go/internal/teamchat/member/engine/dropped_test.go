package engine

import (
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// droppedTeam is team ops held with its sends recovered, and a PEER from repo.2, 3, bounced with
// reason.
func (w *world) droppedTeam(reason string) (paths.TeamID, *fakeTeam) {
	w.t.Helper()
	ops := tid(w.t, "ops")
	f := w.sending(ops)
	w.bounced(ops, 3, reason)
	return ops, f
}

// bounced is a PEER from repo.2, n, bounced by team ops with reason now.
func (w *world) bounced(ops paths.TeamID, n int, reason string) {
	w.t.Helper()
	w.persistBatch(team.Batch{Team: ops, Bounces: []team.Bounce{{ID: evID(n), Room: proto.PurposeMain, From: agent(ops, 2), SentMS: 100, Reason: reason}}})
}

func (w *world) dropped(a wire.DroppedArgs) answer {
	w.t.Helper()
	return w.request(w.t.Context(), wire.OpDropped, a, nil)
}

func droppedOf(a answer) []records.Dropped {
	var out []records.Dropped
	for _, r := range a.out.recs {
		if d, ok := r.(records.Dropped); ok {
			out = append(out, d)
		}
	}
	return out
}

// peerVerdict is a PEER n from repo.2 to repo.1 that a fresh fetch delivers.
func peerVerdict(ops paths.TeamID, n int) proto.Verdict {
	return proto.Verdict{
		Outcome: proto.Deliver, Kind: proto.KindPeer, Class: proto.SenderWorker,
		Event:   proto.Event{ID: evID(n), Sender: agent(ops, 2), OriginTs: 100},
		Content: proto.Content{Text: proto.Text{To: []string{agent(ops, 1)}, Text: "again"}},
	}
}

// Plan 00267 C6: dropped lists the drop ledger, each entry with its sender, times, reason and
// whether its bounce is still owed or posted.
func TestDroppedListsTheLedgerWithItsBounce(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, _ := w.droppedTeam(proto.ReasonRate)
	got := droppedOf(w.dropped(wire.DroppedArgs{}))
	if len(got) != 1 {
		t.Fatalf("dropped %+v, want one", got)
	}
	d := got[0]
	if d.Team != ops || d.ID != evID(3) || d.Room != proto.PurposeMain || d.From != "repo.2+site.podman" || d.SentMS != 100 ||
		d.Reason != proto.ReasonRate || d.Bounce != bounceOwed || d.AtMS != w.clk.WallMS() {
		t.Fatalf("dropped %+v", d)
	}
	owed, _ := w.e.PendingOwed(ops)
	for _, o := range owed {
		check(t, w.e.OwedSent(t.Context(), ops, o))
	}
	if got := droppedOf(w.dropped(wire.DroppedArgs{Team: &ops})); len(got) != 1 || got[0].Bounce != bouncePosted {
		t.Fatalf("after its bounce was posted %+v", got)
	}
}

// --since S lists only the drops of the last S seconds.
func TestDroppedSinceListsOnlyTheLaterDrops(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, _ := w.droppedTeam(proto.ReasonRate)
	w.clk.Advance(time.Hour)
	w.bounced(ops, 4, proto.ReasonStale)
	since := int64(60)
	got := droppedOf(w.dropped(wire.DroppedArgs{SinceS: &since}))
	if len(got) != 1 || got[0].ID != evID(4) {
		t.Fatalf("dropped --since 60 %+v, want the later drop alone", got)
	}
}

// --redeliver re-fetches the item and, when it still passes the trust rules, adds it to pending
// (stale, rate and budget bypassed by the fetch) and takes it off the ledger; its delivery's
// receipt supersedes the bounce.
func TestRedeliverAddsTheItemToPending(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, f := w.droppedTeam(proto.ReasonRate)
	f.setVerdict(evID(3), peerVerdict(ops, 3))
	id := evID(3)
	a := w.dropped(wire.DroppedArgs{Redeliver: &id})
	if a.d.Error != nil {
		t.Fatalf("redeliver = %v", a.d.Error)
	}
	if len(a.out.recs) != 1 {
		t.Fatalf("redeliver wrote %v", a.out.kinds())
	}
	if p, ok := a.out.recs[0].(records.Pending); !ok || p.ID != id || p.Item != records.KindPeer || p.From != "repo.2+site.podman" {
		t.Fatalf("redeliver's record %+v", a.out.recs[0])
	}
	s := w.store(ops)
	if len(s.Pending) != 1 || s.Pending[0].ID != id || s.Pending[0].Item != records.KindPeer || s.Pending[0].From != agent(ops, 2) || s.Pending[0].Room != proto.PurposeMain {
		t.Fatalf("pending %+v", s.Pending)
	}
	if len(s.Dropped) != 0 {
		t.Fatalf("the ledger still holds %+v", s.Dropped)
	}
	if floor, ok := s.Sync.Floor(proto.PurposeMain); !ok || floor.Covers(100, id) {
		t.Fatalf("main's floor %+v covers the redelivered item", floor)
	}
}

// An item a fresh fetch still refuses stays dropped: the refusal names the verdict's reason.
func TestRedeliverOfAnItemStillRefusedIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, f := w.droppedTeam(proto.ReasonSender)
	v := peerVerdict(ops, 3)
	v.Outcome, v.Reason = proto.Drop, proto.ReasonSender
	f.setVerdict(evID(3), v)
	id := evID(3)
	a := w.dropped(wire.DroppedArgs{Redeliver: &id})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeUntrusted {
		t.Fatalf("redeliver of a refused item = %+v", a.d)
	}
	if s := w.store(ops); len(s.Dropped) != 1 || len(s.Pending) != 0 {
		t.Fatalf("after a refused redeliver: dropped %+v, pending %+v", s.Dropped, s.Pending)
	}
}

// An id the ledger does not hold is not-found.
func TestRedeliverOfAnIDNotDroppedIsNotFound(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, _ := w.droppedTeam(proto.ReasonRate)
	id := evID(9)
	a := w.dropped(wire.DroppedArgs{Team: &ops, Redeliver: &id})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotFound {
		t.Fatalf("redeliver of an id not dropped = %+v", a.d)
	}
}
