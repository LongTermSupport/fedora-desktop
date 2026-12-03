package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/faketranscript"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// droppedWorld is a world whose team ops dropped events 1-3 of agent 2, at 2, 5 and 9 ms: the
// first owing its bounce, the others settled.
func droppedWorld(t *testing.T) (*world, *fakeTeam, paths.TeamID) {
	t.Helper()
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.held(ops)
	b := bouncedBatch(ops, "s2", 1, 1)
	for n, at := range []int64{5, 9} {
		b.Drops = append(b.Drops, state.Drop{
			ID: evID(n + 2), Room: proto.PurposeMain, From: agent(ops, 2), SentMS: 1, Reason: proto.ReasonStale, AtMS: at, Bounce: state.BounceNone,
		})
	}
	w.persistBatch(b)
	return w, f, ops
}

func droppedRecords(t *testing.T, out *recorder) []records.Dropped {
	t.Helper()
	var ds []records.Dropped
	for _, r := range out.recs {
		d, ok := r.(records.Dropped)
		if !ok {
			t.Fatalf("a %s record among dropped's", r.Kind())
		}
		ds = append(ds, d)
	}
	return ds
}

// Plan 00267 Task 5.2: dropped lists the drop ledger, each drop with its sender's handle, its
// reason and whether its bounce went; --since keeps those recorded at or after it.
func TestDroppedListsTheLedger(t *testing.T) {
	w, _, ops := droppedWorld(t)
	d, out := w.serve(t.Context(), wire.OpDropped, wire.DroppedArgs{})
	ds := droppedRecords(t, out)
	if d != (wire.Done{}) || len(ds) != 3 || out.flushes != 1 {
		t.Fatalf("dropped = %+v %+v", d, ds)
	}
	hd, ok := proto.AgentHandle(agent(ops, 2), paths.ServerName(ops))
	if !ok {
		t.Fatal("agent 2 has no handle")
	}
	first := records.Dropped{Team: ops, ID: evID(1), Room: proto.PurposeMain, From: hd.String(), SentMS: 1, Reason: proto.ReasonVerb, AtMS: 2, Bounce: state.BounceOwed}
	if ds[0] != first || ds[1].ID != evID(2) || ds[2].ID != evID(3) {
		t.Fatalf("dropped %+v", ds)
	}
	_, out = w.serve(t.Context(), wire.OpDropped, wire.DroppedArgs{SinceMS: 5})
	if ds := droppedRecords(t, out); len(ds) != 2 || ds[0].ID != evID(2) {
		t.Fatalf("dropped --since 5 = %+v", ds)
	}
	other := tid(t, "qa")
	if d := w.done(wire.OpDropped, wire.DroppedArgs{Team: &other}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("dropped --team of a team not held = %+v", d)
	}
}

// --redeliver re-fetches a dropped event and, when it still passes the trust rules, puts it back
// pending, marked redelivered so its room's floor does not drop it again; its drop leaves the
// ledger. An event not in the ledger is not-found, and one that still fails its judgement stays
// dropped.
func TestRedeliverPutsADropBackPending(t *testing.T) {
	w, f, ops := droppedWorld(t)
	f.mu.Lock()
	again := peerItem(ops, 2, 1, "again").Verdict
	again.Kind = proto.KindPeer
	f.verdicts = map[string]proto.Verdict{
		evID(2): again,
		evID(3): {Outcome: proto.Drop, Reason: proto.ReasonSender},
	}
	f.mu.Unlock()
	id := evID(2)
	d, out := w.serve(t.Context(), wire.OpDropped, wire.DroppedArgs{Redeliver: &id})
	ds := droppedRecords(t, out)
	if d != (wire.Done{}) || len(ds) != 1 || ds[0].ID != id || !ds[0].Redelivered {
		t.Fatalf("redeliver = %+v %+v\n%s", d, ds, w.log.String())
	}
	s := w.store(ops)
	if len(s.Drops) != 2 || s.Drops[0].ID != evID(1) || s.Drops[1].ID != evID(3) {
		t.Fatalf("drops after the redelivery %+v", s.Drops)
	}
	if len(s.Pending) != 1 || s.Pending[0].ID != id || !s.Pending[0].Redelivered || s.Pending[0].Item != records.KindPeer || s.Pending[0].From != agent(ops, 2) {
		t.Fatalf("pending after the redelivery %+v", s.Pending)
	}
	if d := w.done(wire.OpDropped, wire.DroppedArgs{Redeliver: &id}); d.Error == nil || d.Error.Code != exits.CodeNotFound {
		t.Fatalf("a second redelivery = %+v", d)
	}
	still := evID(3)
	if d := w.done(wire.OpDropped, wire.DroppedArgs{Redeliver: &still}); d.Error == nil || d.Error.Code != exits.CodeUntrusted ||
		!strings.Contains(d.Error.Message, proto.ReasonSender) {
		t.Fatalf("a redelivery that still drops = %+v", d)
	}
	if s := w.store(ops); len(s.Drops) != 2 || len(s.Pending) != 1 {
		t.Fatalf("a refused redelivery changed the store: %+v %+v", s.Drops, s.Pending)
	}
	f.mu.Lock()
	f.refetchErrs = map[string]error{evID(1): team.ErrItemGone}
	f.mu.Unlock()
	gone := evID(1)
	if d := w.done(wire.OpDropped, wire.DroppedArgs{Redeliver: &gone}); d.Error == nil || d.Error.Code != exits.CodeNotFound {
		t.Fatalf("a redelivery of an event the server no longer serves = %+v", d)
	}
}

// A drop whose bounce is still owed is redelivered the same way, and its bounce stays owed: the
// sender is told of the drop, and the delivered receipt the item's proof owes (a later `at`)
// supersedes it at the sender's status.
func TestRedeliverOfADropWhoseBounceIsOwed(t *testing.T) {
	w, f, ops := droppedWorld(t)
	owed := evID(1)
	f.mu.Lock()
	again := peerItem(ops, 1, 1, "again").Verdict
	again.Kind = proto.KindPeer
	f.verdicts = map[string]proto.Verdict{owed: again}
	f.mu.Unlock()
	if s := w.store(ops); len(s.Outgoing) != 1 || s.Drops[0].Bounce != state.BounceOwed {
		t.Fatalf("before: %+v %+v", s.Drops, s.Outgoing)
	}
	if d, out := w.serve(t.Context(), wire.OpDropped, wire.DroppedArgs{Redeliver: &owed}); d != (wire.Done{}) || len(droppedRecords(t, out)) != 1 {
		t.Fatalf("redeliver of an owed drop = %+v", d)
	}
	s := w.store(ops)
	if slices.ContainsFunc(s.Drops, func(d state.Drop) bool { return d.ID == owed }) ||
		len(s.Pending) != 1 || s.Pending[0].ID != owed || !s.Pending[0].Redelivered {
		t.Fatalf("after: drops %+v pending %+v", s.Drops, s.Pending)
	}
	if len(s.Outgoing) != 1 || s.Outgoing[0].Of != owed || s.Outgoing[0].State != proto.ReceiptBounced {
		t.Fatalf("the bounce owed after the redelivery: %+v", s.Outgoing)
	}
}

// A redelivered item's proof owes its sender the delivered receipt, as any agent item's does.
func TestARedeliveredItemsProofOwesItsDeliveredReceipt(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	it := peerItem(a, 3, startWall, "again")
	it.Pending.Redelivered, it.Pending.Late = true, true
	text := pw.deliver(a, true, it)
	outgoingIs(t, pw.store(a))
	pw.tr.Record(text, faketranscript.Idle, 0)
	pw.settled(a)
	outgoingIs(t, pw.store(a), delivered(3, it.Pending.From))
}

// A redelivered item is never judged against its room's floor at its rejudge: the floor passed
// it when it was dropped, and the member asked for it.
func TestARedeliveredItemIsNotCoveredByItsFloor(t *testing.T) {
	ops := tid(t, "ops")
	v := peerItem(ops, 2, 1, "again").Verdict
	p := state.Pending{ID: evID(2), Room: proto.PurposeMain, Item: records.KindPeer, SentMS: 1, From: agent(ops, 2)}
	h := &held{id: ops, store: &state.Store{Pending: []state.Pending{p}, Sync: state.Sync{FloorMS: map[string]int64{proto.PurposeMain: 10}}}}
	e := &Engine{}
	if why, reason := e.rejudge(h, evID(2), v); why == "" || reason != "" {
		t.Fatalf("an item under its floor: %q %q; want it covered, bouncing nothing", why, reason)
	}
	h.store.Pending[0].Redelivered = true
	if why, reason := e.rejudge(h, evID(2), v); why+reason != "" {
		t.Fatalf("a redelivered item under its floor: %q %q", why, reason)
	}
}
