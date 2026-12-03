package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// outgoingCap is the store's cap on receipts owed, which fills before the drop ledger's.
const outgoingCap = 128

// bounced is the n-th event's drop, owed its bounce, and that bounce, as a batch carries them.
func bounced(ops paths.TeamID, n int) (state.Drop, state.Outgoing) {
	from := agent(ops, 2)
	return state.Drop{ID: evID(n), Room: proto.PurposeMain, From: from, SentMS: 1, Reason: proto.ReasonVerb, AtMS: 2, Bounce: state.BounceOwed},
		state.Outgoing{Of: evID(n), To: []string{from}, State: proto.ReceiptBounced, Reason: proto.ReasonVerb, AtMS: 2}
}

// bouncedBatch is a batch at position next carrying the drops and bounces of events from..to.
func bouncedBatch(ops paths.TeamID, next string, from, to int) team.Batch {
	b := team.Batch{Team: ops, NextBatch: next, Counts: team.Counts{Ignored: 1}}
	for n := from; n <= to; n++ {
		d, o := bounced(ops, n)
		b.Drops, b.Bounces = append(b.Drops, d), append(b.Bounces, o)
	}
	return b
}

// Plan 00267 Task 4.1: the admin's redaction of a pending item is a loss its sender is bounced
// for (`redacted`), the drop in the ledger in the batch's write; a HUMAN's too. An item awaiting
// its proof is left to the proof, and one already settled owes nothing more.
func TestARedactedItemIsBounced(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	w.persist(ops, humanItem(ops, 1, 1, "a"), peerItem(ops, 2, 2, "b"), peerItem(ops, 3, 3, "c"))
	w.persistBatch(team.Batch{Team: ops, NextBatch: "s2", Redacts: []string{evID(1), evID(2), evID(9)}})
	s := w.store(ops)
	if len(s.Pending) != 1 || s.Pending[0].ID != evID(3) {
		t.Fatalf("pending after the redaction: %+v", s.Pending)
	}
	if len(s.Drops) != 2 || s.Drops[0].ID != evID(1) || s.Drops[1].ID != evID(2) ||
		s.Drops[0].Reason != proto.ReasonRedacted || s.Drops[1].Bounce != state.BounceOwed || s.Drops[1].From != agent(ops, 2) {
		t.Fatalf("the drop ledger after the redaction: %+v", s.Drops)
	}
	bounce := func(n int, to string) state.Outgoing {
		return state.Outgoing{Of: evID(n), To: []string{to}, State: proto.ReceiptBounced, Reason: proto.ReasonRedacted}
	}
	outgoingIs(t, s, bounce(1, alice(ops)), bounce(2, agent(ops, 2)))
	w.persistBatch(team.Batch{Team: ops, NextBatch: "s3", Redacts: []string{evID(2)}})
	outgoingIs(t, w.store(ops), bounce(1, alice(ops)), bounce(2, agent(ops, 2)))
}

// An item the session may already have read (handed to a recv, or in a delivery watched as
// missed) is left to its ack or late find when the admin redacts it: it is neither dropped nor
// bounced `redacted`, so its delivered receipt is still owed (Plan 00267 Phase 4 review).
func TestARedactionLeavesAnItemTheSessionMayHaveRead(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Pending = append(s.Pending, peerItem(ops, 2, 2, "b").Pending)
	s.Missed = append(s.Missed, state.Missed{Nonce: "0badf00d", IDs: []string{evID(2)}, AtMS: 1})
	w.heldWith(ops, s)
	untouched := func(tm paths.TeamID, what string) {
		t.Helper()
		if s := w.store(tm); len(s.Pending) != 1 || len(s.Drops) != 0 || len(s.Outgoing) != 0 {
			t.Fatalf("a redaction of an item %s: pending %+v, drops %+v, owed %+v", what, s.Pending, s.Drops, s.Outgoing)
		}
	}
	w.persistBatch(team.Batch{Team: ops, NextBatch: "s2", Redacts: []string{evID(2)}})
	untouched(ops, "watched as missed")
	dev := tid(t, "dev")
	w.held(dev)
	w.persist(dev, peerItem(dev, 1, 1, "a"))
	if _, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{}); out.kinds() != "peer" {
		t.Fatalf("recv = %s", out.kinds())
	}
	w.persistBatch(team.Batch{Team: dev, NextBatch: "s3", Redacts: []string{evID(1)}})
	untouched(dev, "handed to a recv")
}

// Tasks 2.1 and 2.3 of Plan 00267: a batch's drops and their bounces are written with it, each
// once though the batch is judged again; when the store cannot hold a bounce owed, the whole
// batch is refused, loudly, and nothing of it is kept, so it is fetched and judged again.
func TestPersistWritesTheDropLedgerAndRefusesWhenFull(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	b := bouncedBatch(ops, "s1", 1, 1)
	w.persistBatch(b)
	w.persistBatch(b)
	s := w.store(ops)
	if len(s.Drops) != 1 || s.Drops[0] != b.Drops[0] || len(s.Outgoing) != 1 || s.Outgoing[0].Of != evID(1) {
		t.Fatalf("the store's drops %+v, outgoing %+v", s.Drops, s.Outgoing)
	}
	w.persistBatch(bouncedBatch(ops, "s2", 2, outgoingCap))
	if _, err := w.e.Persist(t.Context(), bouncedBatch(ops, "s3", outgoingCap+1, outgoingCap+1)); err == nil {
		t.Fatal("a bounce past a full queue was persisted")
	}
	s = w.store(ops)
	if len(s.Drops) != outgoingCap || len(s.Outgoing) != outgoingCap || s.Sync.NextBatch != "s2" {
		t.Fatalf("part of a refused batch was kept: %d drops, %d owed, position %s", len(s.Drops), len(s.Outgoing), s.Sync.NextBatch)
	}
	var counts team.Counts
	w.local(func() { counts = w.e.teams[ops].counts })
	if counts.Ignored != 3 {
		t.Fatalf("a refused batch's counts were kept: %+v", counts)
	}
}

// Plan 00267 Task 4.1d (row 37): an answer the judge recorded and did not show (an ack, or a stale
// answer) owes its sender a `recorded` receipt, queued in the batch's write, once though the batch
// is written again; an answer that is shown owes none here (its proof owes delivered). A queue
// with no room for it refuses the batch, loudly, as a bounce does.
func TestARecordedAnswerOwesARecordedReceipt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	from := agent(ops, 2)
	answers := func(next string, n int) team.Batch {
		return team.Batch{Team: ops, NextBatch: next, Answered: []team.Answer{
			{Ping: evID(900), From: from, Verb: proto.VerbAck, ID: evID(n), OriginMS: 1, Recorded: true},
			{Ping: evID(900), From: from, Verb: proto.VerbDone, ID: evID(n + 1), OriginMS: 1},
		}}
	}
	b := answers("s1", 1)
	w.persistBatch(b)
	w.persistBatch(b)
	outgoingIs(t, w.store(ops), state.Outgoing{Of: evID(1), To: []string{from}, State: proto.ReceiptRecorded})
	w.persistBatch(bouncedBatch(ops, "s2", 10, 10+outgoingCap-2))
	if _, err := w.e.Persist(t.Context(), answers("s3", 500)); err == nil {
		t.Fatal("a recorded receipt past a full queue was persisted")
	}
	if s := w.store(ops); len(s.Outgoing) != outgoingCap || s.Sync.NextBatch != "s2" {
		t.Fatalf("part of a refused batch was kept: %d owed, position %s", len(s.Outgoing), s.Sync.NextBatch)
	}
}

// Plan 00267 C2: a batch whose own drops owe more bounces than the queue can ever hold, met by
// an empty queue, is written rather than refused on every fetch: the bounces that fit are
// queued, and each drop past them owes none, its withheld bounce named in link.log.
func TestABatchOwingMoreBouncesThanTheQueueCapIsWrittenOnAnEmptyQueue(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	n := outgoingCap + 3
	w.persistBatch(bouncedBatch(ops, "s1", 1, n))
	s := w.store(ops)
	if len(s.Drops) != n || len(s.Outgoing) != outgoingCap || s.Drops[n-1].Bounce != state.BounceNone || s.Drops[outgoingCap-1].Bounce != state.BounceOwed {
		t.Fatalf("drops %d (last %s), outgoing %d; want all %d drops, the first %d owing a queued bounce", len(s.Drops), s.Drops[len(s.Drops)-1].Bounce, len(s.Outgoing), n, outgoingCap)
	}
	if l := w.log.String(); !strings.Contains(l, evID(n)+": verb, its bounce withheld") || strings.Contains(l, evID(outgoingCap)+": verb, its bounce withheld") {
		t.Fatalf("link.log does not name exactly the withheld bounces: %q", l)
	}
}

// The drop ledger keeps its newest 256 drops owing no bounce: a batch past that many keeps every
// owed bounce queued and the ledger at its cap, and is still written.
func TestABatchPastTheLedgerCapKeepsTheOwedBounces(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	n := 300
	w.persistBatch(bouncedBatch(ops, "s1", 1, n))
	s := w.store(ops)
	owed := 0
	for _, d := range s.Drops {
		if d.Bounce == state.BounceOwed {
			owed++
		}
	}
	if len(s.Drops) != 256 || owed != outgoingCap || len(s.Outgoing) != outgoingCap {
		t.Fatalf("drops %d owing %d, outgoing %d; want the ledger at 256, every queued bounce's drop kept", len(s.Drops), owed, len(s.Outgoing))
	}
}

// Task 2.3 of Plan 00267: an owed receipt is the team's until the homeserver has it, after a
// restart too; posting it takes it out, settles its drop and wakes the sender's wait.
func TestOwedReceiptsAreKeptUntilPosted(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ops := tid(t, "ops")
	w.held(ops)
	w.persistBatch(bouncedBatch(ops, "s1", 1, 2))
	w.restart(state.DeliveryWait)
	w.readd(ops)
	owed := w.e.OwedReceipts(ops)
	if len(owed) != 2 || owed[0].Of != evID(1) {
		t.Fatalf("owed after a restart: %+v", owed)
	}
	_, changed := w.e.PendingReceipts(ops)
	check(t, w.e.ReceiptPosted(t.Context(), ops, owed[0]))
	select {
	case <-changed:
	default:
		t.Fatal("posting a receipt did not wake the sender")
	}
	s := w.store(ops)
	if len(s.Outgoing) != 1 || s.Outgoing[0].Of != evID(2) || s.Drops[0].Bounce != state.BounceSent || s.Drops[1].Bounce != state.BounceOwed {
		t.Fatalf("after posting: outgoing %+v, drops %+v", s.Outgoing, s.Drops)
	}
	check(t, w.e.ReceiptPosted(t.Context(), ops, owed[0]))
	if got := w.e.OwedReceipts(tid(t, "none")); got != nil {
		t.Fatalf("a team not held owes %+v", got)
	}
}

// Task 2.3: the deliver loop's write refuses a delivery of HUMAN items while the read receipt
// queue has no room for the receipts their proofs will owe, and hands nothing; a delivery of
// agent items, which owe none, still goes.
func TestADeliveryWaitsForRoomForItsReadReceipts(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	for i := range 1024 {
		check(t, s.AddReceipt(state.Receipt{ID: evID(10_000 + i), Room: proto.PurposeMain}))
	}
	peer := humanItem(ops, 2, 2, "")
	peer.Pending.Item, peer.Pending.From = records.KindPeer, agent(ops, 2)
	s.Pending = append(s.Pending, humanItem(ops, 1, 1, "hello").Pending, peer.Pending)
	a := state.Awaiting{Nonce: "0badf00d", IDs: []string{evID(1)}, AtMS: 1, Written: state.WrittenUnknown}
	if err := handTo(&s, a); !errors.Is(err, state.ErrFull) || len(s.Awaiting) != 0 || s.Pending[0].Handed != nil {
		t.Fatalf("a HUMAN delivery with no room for its receipt: %v, awaiting %+v", err, s.Awaiting)
	}
	a.IDs = []string{evID(2)}
	if err := handTo(&s, a); err != nil || len(s.Awaiting) != 1 || s.Pending[1].Handed == nil {
		t.Fatalf("an agent delivery: %v, awaiting %+v", err, s.Awaiting)
	}
}

// Task 2.3: a proof whose read receipt finds the queue full is refused, so the round tries again,
// never proven without its receipt.
func TestAProofNeverLosesItsReadReceipt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	nonce := "0badf00d"
	full := func() state.Store {
		s := w.newStore(ops)
		for i := range 1024 {
			check(t, s.AddReceipt(state.Receipt{ID: evID(10_000 + i), Room: proto.PurposeMain}))
		}
		it := humanItem(ops, 1, 1, "hello")
		it.Pending.Handed = &nonce
		s.Pending = append(s.Pending, it.Pending)
		return s
	}
	s := full()
	a := state.Awaiting{Nonce: nonce, IDs: []string{evID(1)}, AtMS: 1, Written: state.WrittenYes}
	if _, err := w.e.prove(&s, a, 5); err == nil {
		t.Fatal("a proof with no room for its read receipt was taken")
	}
	s = full()
	m := state.Missed{Nonce: nonce, IDs: []string{evID(1)}, AtMS: 1}
	if _, _, err := w.e.findLate(&s, m, 5); err == nil {
		t.Fatal("a late find with no room for its read receipt was taken")
	}
}
