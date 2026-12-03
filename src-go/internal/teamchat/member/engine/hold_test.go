package engine

import (
	"errors"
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

// fullShare is a store of ops whose pending's agent share is full.
func fullShare(w *world, ops paths.TeamID) state.Store {
	s := w.newStore(ops)
	for i := range agentShare {
		s.Pending = append(s.Pending, agentItem(ops, 10_000+i, false).Pending)
	}
	return s
}

// overflowBatch is a batch of n agent items, each owing a rate bounce when it overflows.
func overflowBatch(ops paths.TeamID, n int) team.Batch {
	b := team.Batch{Team: ops, NextBatch: "s1"}
	for i := range n {
		b.Items = append(b.Items, agentItem(ops, 1+i, true))
	}
	return b
}

// Plan 00267 C4: one batch can owe more bounces than `outgoing` can ever hold (a gap fill reads
// up to 2000 events into one batch). With the queue empty it is written: the bounces that fit
// are queued, and each drop past them owes none, so the sync never stalls on a batch no drain
// could make room for.
func TestABatchOwingMoreBouncesThanTheQueueHoldsIsWritten(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.heldWith(ops, fullShare(w, ops))
	n := outgoingCap + 2
	if _, err := w.e.Persist(t.Context(), overflowBatch(ops, n)); err != nil {
		t.Fatalf("a batch owing %d bounces was refused with the queue empty: %v", n, err)
	}
	got := w.store(ops)
	owed, none := 0, 0
	for _, d := range got.Drops {
		switch d.Bounce {
		case state.BounceOwed:
			owed++
		case state.BounceNone:
			none++
		}
	}
	if len(got.Outgoing) != outgoingCap || owed != outgoingCap || none != n-outgoingCap {
		t.Fatalf("outgoing %d, drops owing %d, owing none %d; want %d queued and %d kept owing none", len(got.Outgoing), owed, none, outgoingCap, n-outgoingCap)
	}
	var counts team.Counts
	w.local(func() { counts = w.e.teams[ops].counts })
	if counts.DroppedBy[proto.ReasonRate] != int64(n) {
		t.Fatalf("counts %+v, want %d rate drops", counts, n)
	}
}

// The same batch meeting a queue that still holds a receipt waits, refused loudly, until the
// receipt sender drains it (the Phase 2 stall): only an empty queue spills bounces.
func TestABatchOwingMoreBouncesThanTheQueueHoldsWaitsForAnEmptyQueue(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := fullShare(w, ops)
	from := agent(ops, 2)
	s.Drops = []state.Drop{{ID: evID(9_000), Room: proto.PurposeMain, From: from, SentMS: 1, Reason: proto.ReasonRate, AtMS: 2, Bounce: state.BounceOwed}}
	s.Outgoing = []state.Outgoing{{Of: evID(9_000), To: []string{from}, State: proto.ReceiptBounced, Reason: proto.ReasonRate, AtMS: 2}}
	w.heldWith(ops, s)
	if _, err := w.e.Persist(t.Context(), overflowBatch(ops, outgoingCap+2)); !errors.Is(err, state.ErrFull) {
		t.Fatalf("a batch owing more bounces than the queue's free room, past a queued receipt: %v; want refused full", err)
	}
	if got := w.store(ops); len(got.Drops) != 1 || len(got.Outgoing) != 1 || got.Sync.NextBatch == "s1" {
		t.Fatalf("part of the refused batch was kept: drops %d, outgoing %d, position %s", len(got.Drops), len(got.Outgoing), got.Sync.NextBatch)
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
	// A hold further ahead than the horizon (the wall clock stepped back since it was written)
	// falls due no later than the horizon.
	_, due = lookAt(h, now, 5_000-2*proto.HoldHorizonMs)
	if want := now + time.Duration(proto.HoldHorizonMs)*time.Millisecond; due != want {
		t.Fatalf("a hold past the horizon is due at %s; want %s", due, want)
	}
}
