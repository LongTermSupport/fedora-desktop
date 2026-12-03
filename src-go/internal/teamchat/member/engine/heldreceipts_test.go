package engine

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// heldStore is a store of ops holding ps, each sent at startWall.
func heldStore(w *world, ops paths.TeamID, ps ...state.Pending) state.Store {
	s := w.newStore(ops)
	s.Pending = append(s.Pending, ps...)
	return s
}

// agentPending is the n-th event, an agent's PEER item sent at startWall.
func agentPending(ops paths.TeamID, n int) state.Pending {
	return state.Pending{ID: evID(n), Room: proto.PurposeMain, Item: records.KindPeer, SentMS: startWall, From: agent(ops, 2)}
}

// Plan 00267 Task 4.1b (C2): an agent item not proven heldAfter after it was sent owes its sender
// a `held` receipt naming why it waits: its limit or forge recheck, missing, or a delivery that
// is not live (absent). An item in flight, a HUMAN item (its m.read), the admin's item, or one
// waiting with nothing holding it on a live delivery owes none; nor does one younger than
// heldAfter, or one already told that reason.
func TestHeldIsOwedOncePerReason(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ops := tid(t, "ops")
	handed := agentPending(ops, 2)
	handed.Handed = new("0badf00d")
	missing := agentPending(ops, 3)
	missing.Held, missing.Repeat = true, true
	rate := agentPending(ops, 4)
	rate.NotBefore, rate.HeldWhy = startWall+2*heldAfterMS, proto.ReasonRate
	forge := agentPending(ops, 5)
	forge.NotBefore, forge.HeldWhy = startWall+heldAfterMS, proto.ReasonUnresolved
	human := humanItem(ops, 6, startWall, "hi").Pending
	admin := agentPending(ops, 7)
	admin.Item, admin.From = records.KindNotice, proto.AdminID(paths.ServerName(ops))
	s := heldStore(w, ops, agentPending(ops, 1), handed, missing, rate, forge, human, admin)
	sent := map[string]string{}
	if got := heldOwed(&s, sent, false, startWall+heldAfterMS-1); len(got) != 0 {
		t.Fatalf("items younger than heldAfter owe %+v", got)
	}
	now := startWall + heldAfterMS
	held := func(n int, why string) state.Outgoing {
		return state.Outgoing{Of: evID(n), To: []string{agent(ops, 2)}, State: proto.ReceiptHeld, Reason: why, AtMS: now}
	}
	s.Outgoing = heldOwed(&s, sent, false, now)
	outgoingIs(t, s, held(1, proto.ReasonAbsent), held(3, proto.ReasonMissing), held(4, proto.ReasonRate), held(5, proto.ReasonUnresolved))
	if got := heldOwed(&s, sent, false, now+1); len(got) != 0 {
		t.Fatalf("a reason told already is told again: %+v", got)
	}
	s.Outgoing = heldOwed(&s, sent, true, now+1)
	if len(s.Outgoing) != 0 {
		t.Fatalf("a live delivery with nothing holding its items owes %+v", s.Outgoing)
	}
	s.Pending[0].Held = true
	s.Outgoing = heldOwed(&s, sent, true, now+1)
	outgoingIs(t, s, held(1, proto.ReasonMissing))
}

// Task 4.1b's pass runs on the status heartbeat, so a held team's items are told without any
// other event.
func TestTheHeartbeatRunsTheHeldPass(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ops := tid(t, "ops")
	w.heldWith(ops, heldStore(w, ops, agentPending(ops, 1)))
	w.advanceTo(startWall + heldAfterMS + statusHeartbeat.Milliseconds())
	w.until(func() bool { return len(w.store(ops).Outgoing) == 1 })
}

// Task 4.1b in the engine: the pass queues each held receipt owed outside the proofs' reserve,
// once; a receipt the full queue refuses is not remembered as told, so a later pass tells it.
func TestTheHeldPassQueuesEachReceiptOnce(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ops := tid(t, "ops")
	w.heldWith(ops, heldStore(w, ops, agentPending(ops, 1)))
	w.advanceTo(startWall + heldAfterMS)
	w.local(w.e.heldPass)
	w.local(w.e.heldPass)
	outgoingIs(t, w.store(ops), state.Outgoing{Of: evID(1), To: []string{agent(ops, 2)}, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent})
	check(t, w.e.ReceiptPosted(t.Context(), ops, w.e.OwedReceipts(ops)[0]))
	w.persistBatch(bouncedBatch(ops, "s1", 10, 10+outgoingCap-1))
	w.restart(state.DeliveryWait)
	w.readd(ops)
	w.local(w.e.heldPass)
	if s := w.store(ops); len(s.Outgoing) != outgoingCap {
		t.Fatalf("a held receipt past a full queue: %d owed", len(s.Outgoing))
	}
	var remembered int
	w.local(func() { remembered = len(w.e.teams[ops].heldSent) })
	if remembered != 0 {
		t.Fatalf("a held receipt the queue refused is remembered as told")
	}
}
