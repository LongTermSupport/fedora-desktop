package engine

import (
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// agentShare is pending's room for agent items: its cap less the reserve HUMAN and TIMEOUT
// items keep.
const agentShare = 2048 - 256

// agentItem is the n-th event, an agent's PEER, as a batch carries it; with its overflow, the
// rate drop and bounce it becomes when pending's agent share is full (Plan 00267 C4).
func agentItem(ops paths.TeamID, n int, overflow bool) team.Item {
	from := agent(ops, 2)
	it := peerItem(ops, n, 1, "")
	if overflow {
		it.Overflow = &team.Overflow{
			Drop:   state.Drop{ID: evID(n), Room: proto.PurposeMain, From: from, SentMS: 1, Reason: proto.ReasonRate, AtMS: 2, Bounce: state.BounceOwed},
			Bounce: &state.Outgoing{Of: evID(n), To: []string{from}, State: proto.ReceiptBounced, Reason: proto.ReasonRate, AtMS: 2},
		}
	}
	return it
}

// Task 3.1 of Plan 00267 (C4's bound): with pending's agent share full, an agent item is never
// lost and never stalls the sync: it is dropped for rate and its sender told, in the batch's
// one write, counted as a rate drop. An item with no bounce to owe still refuses the batch,
// loudly, as before.
func TestAFullAgentShareBouncesRate(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	for i := range agentShare {
		s.Pending = append(s.Pending, agentItem(ops, 10_000+i, false).Pending)
	}
	w.heldWith(ops, s)
	b := team.Batch{Team: ops, NextBatch: "s1", Items: []team.Item{agentItem(ops, 1, true), humanItem(ops, 2, 1, "hi")}}
	w.persistBatch(b)
	got := w.store(ops)
	if len(got.Pending) != agentShare+1 || got.Pending[agentShare].ID != evID(2) {
		t.Fatalf("pending holds %d, the last %s; want the HUMAN item added beside a full agent share", len(got.Pending), got.Pending[len(got.Pending)-1].ID)
	}
	if len(got.Drops) != 1 || got.Drops[0].Reason != proto.ReasonRate || len(got.Outgoing) != 1 || got.Outgoing[0].Reason != proto.ReasonRate {
		t.Fatalf("the overflow's drop %+v, bounce %+v; want a rate bounce", got.Drops, got.Outgoing)
	}
	var counts team.Counts
	w.local(func() { counts = w.e.teams[ops].counts })
	if counts.DroppedBy[proto.ReasonRate] != 1 {
		t.Fatalf("counts %+v, want one rate drop", counts)
	}
	if _, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s2", Items: []team.Item{agentItem(ops, 3, false)}}); err == nil {
		t.Fatal("an item with no overflow past a full agent share was lost, not refused")
	}
}

// Plan 00267 C4 ("never stall"): an agent item that owes no bounce (an admin's notice, an item
// carrying a receipt) still has its overflow, a rate drop with no bounce owed and none queued,
// kept in the ledger for `dropped --redeliver`; a full agent share does not refuse its batch.
func TestAFullAgentShareDropsAnItemOwingNoBounce(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	for i := range agentShare {
		s.Pending = append(s.Pending, agentItem(ops, 10_000+i, false).Pending)
	}
	w.heldWith(ops, s)
	quiet := agentItem(ops, 1, false)
	quiet.Overflow = &team.Overflow{Drop: state.Drop{ID: evID(1), Room: proto.PurposeMain, From: agent(ops, 2), SentMS: 1, Reason: proto.ReasonRate, AtMS: 2, Bounce: state.BounceNone}}
	if _, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s1", Items: []team.Item{quiet}}); err != nil {
		t.Fatalf("a full agent share refused an item owing no bounce: %v", err)
	}
	got := w.store(ops)
	if len(got.Pending) != agentShare || len(got.Drops) != 1 || got.Drops[0].Bounce != state.BounceNone || len(got.Outgoing) != 0 {
		t.Fatalf("pending %d, drops %+v, outgoing %+v; want a rate drop owing no bounce, none queued", len(got.Pending), got.Drops, got.Outgoing)
	}
}

// Plan 00267 C4: an item the budget counted held back and a full agent share then drops for
// rate is not in the `held back:` line, which promises its delivery later.
func TestAnOverflowedItemIsNotCountedHeldBack(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	for i := range agentShare {
		s.Pending = append(s.Pending, agentItem(ops, 10_000+i, false).Pending)
	}
	w.heldWith(ops, s)
	it := agentItem(ops, 1, true)
	it.HeldBack = true
	w.persistBatch(team.Batch{Team: ops, NextBatch: "s1", Items: []team.Item{it}, HeldBack: map[string]int64{agent(ops, 2): 1}})
	var held map[string]int64
	w.local(func() { held = w.e.teams[ops].delivery.heldBack })
	if held[agent(ops, 2)] != 0 {
		t.Fatalf("held back %v after the item overflowed; want none", held)
	}
}

// Task 3.1 (C3): the deliver loop leaves an item held for rate or budget until its time, and
// falls due then; at its time it is delivered.
func TestAHeldItemWaitsForItsTime(t *testing.T) {
	ops := tid(t, "ops")
	waiting := agentItem(ops, 1, false).Pending
	waiting.NotBefore, waiting.HeldWhy = 5_000, proto.ReasonBudget
	h := &held{id: ops, store: &state.Store{Pending: []state.Pending{waiting, agentItem(ops, 2, false).Pending}}}
	now := 10 * time.Second
	before, due := lookAt(h, now, 4_000)
	if len(before.items) != 1 || before.items[0].ID != evID(2) || due != now+time.Second {
		t.Fatalf("before its time: items %v, due %s; want the other item, due in 1s", before.items, due)
	}
	at, due := lookAt(h, now, 5_000)
	if len(at.items) != 2 || due != 0 {
		t.Fatalf("at its time: items %v, due %s; want both, nothing due", at.items, due)
	}
}
