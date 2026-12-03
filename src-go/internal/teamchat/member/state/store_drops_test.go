package state

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// dropOf is a drop of the n-th event from the other agent, its bounce in this state.
func dropOf(n int, bounce string) Drop {
	return Drop{ID: eventID(n), Room: proto.PurposeMain, From: otherID, SentMS: 11, Reason: proto.ReasonVerb, AtMS: 12, Bounce: bounce}
}

// bounceOf is the bounced receipt a drop of the n-th event owes the other agent.
func bounceOf(n int) Outgoing {
	return Outgoing{Of: eventID(n), To: []string{otherID}, State: proto.ReceiptBounced, Reason: proto.ReasonVerb, AtMS: 12}
}

// TestDropLedgerRoundTrips: a store with drops and receipts owed is written and read back the
// same, and a store with neither writes neither key, so a store an older link wrote reads.
func TestDropLedgerRoundTrips(t *testing.T) {
	s := sampleStore(t)
	data, err := s.encode()
	check(t, err)
	if strings.Contains(string(data), `"drops"`) || strings.Contains(string(data), `"outgoing"`) {
		t.Fatalf("a store with no drops wrote the keys: %s", data)
	}
	check(t, s.AddDrop(dropOf(1, BounceOwed)))
	check(t, s.AddOutgoing(bounceOf(1)))
	check(t, s.AddDrop(dropOf(2, BounceNone)))
	data, err = s.encode()
	check(t, err)
	got, err := DecodeStore(data)
	check(t, err)
	if len(got.Drops) != 2 || got.Drops[0] != dropOf(1, BounceOwed) || len(got.Outgoing) != 1 || got.Outgoing[0].Of != eventID(1) {
		t.Fatalf("read back %+v %+v", got.Drops, got.Outgoing)
	}
	// An empty list is written absent, so one present and empty is not the writer's.
	empty := sampleStore(t)
	data, err = empty.encode()
	check(t, err)
	for _, key := range []string{`"drops":[],`, `"outgoing":[],`} {
		if _, err := DecodeStore([]byte(strings.Replace(string(data), `"outbox":`, key+`"outbox":`, 1))); !errors.Is(err, ErrInvalid) {
			t.Errorf("a store with %s read = %v, want a refusal", key, err)
		}
	}
}

func TestDropLedgerRules(t *testing.T) {
	for name, mutate := range map[string]func(*Store){
		"drop bad id":             func(s *Store) { s.Drops[0].ID = "$short" },
		"drop bad room":           func(s *Store) { s.Drops[0].Room = "lobby" },
		"drop bad from":           func(s *Store) { s.Drops[0].From = "@alice:other" },
		"drop bad reason":         func(s *Store) { s.Drops[0].Reason = proto.IgnoreSeen },
		"drop bad bounce":         func(s *Store) { s.Drops[0].Bounce = "maybe" },
		"drop bad time":           func(s *Store) { s.Drops[0].AtMS = -1 },
		"drop twice":              func(s *Store) { s.Drops = append(s.Drops, s.Drops[0]) },
		"owed with no receipt":    func(s *Store) { s.Outgoing = nil },
		"receipt bad of":          func(s *Store) { s.Outgoing[0].Of = "$short" },
		"receipt to nobody":       func(s *Store) { s.Outgoing[0].To = []string{} },
		"receipt to an outsider":  func(s *Store) { s.Outgoing[0].To = []string{"@alice:other"} },
		"receipt bad state":       func(s *Store) { s.Outgoing[0].State = "lost" },
		"receipt held, no reason": func(s *Store) { s.Outgoing[0].State, s.Outgoing[0].Reason = proto.ReceiptHeld, "" },
		"delivered with a reason": func(s *Store) { s.Outgoing[0].State = proto.ReceiptDelivered },
		"receipt twice":           func(s *Store) { s.Outgoing = append(s.Outgoing, s.Outgoing[0]) },
	} {
		s := sampleStore(t)
		check(t, s.AddDrop(dropOf(1, BounceOwed)))
		check(t, s.AddOutgoing(bounceOf(1)))
		mutate(&s)
		if _, err := s.encode(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: encode = %v, want a refusal", name, err)
		}
	}
}

// TestDropLedgerRefusesLoudlyWhenFull is Task 2.1: a full ledger makes room by forgetting its
// oldest settled drop (no bounce owed), and refuses a new drop, loudly, when every entry still
// owes its bounce; it never loses an owed one. A drop already held is not added twice.
func TestDropLedgerRefusesLoudlyWhenFull(t *testing.T) {
	s := sampleStore(t)
	check(t, s.AddDrop(dropOf(0, BounceSent)))
	for i := 1; i < capDrops; i++ {
		check(t, s.AddDrop(dropOf(i, BounceOwed)))
	}
	check(t, s.AddDrop(dropOf(5, BounceOwed)))
	if len(s.Drops) != capDrops {
		t.Fatalf("a drop already held was added again: %d entries", len(s.Drops))
	}
	check(t, s.AddDrop(dropOf(capDrops, BounceOwed)))
	if len(s.Drops) != capDrops || s.Drops[0].ID != eventID(1) {
		t.Fatalf("the settled drop was not the one forgotten: %d entries from %s", len(s.Drops), s.Drops[0].ID)
	}
	err := s.AddDrop(dropOf(capDrops+1, BounceNone))
	var full *FullError
	if !errors.As(err, &full) || full.List != "drops" || !errors.Is(err, ErrFull) {
		t.Fatalf("a drop past a ledger of owed bounces = %v, want the drops list full", err)
	}
	if len(s.Drops) != capDrops || s.Drops[0].ID != eventID(1) {
		t.Fatal("a refused drop changed the ledger")
	}
}

// TestOutgoingQueue is Task 2.3's queue: refused loudly when full, a receipt already queued not
// queued twice, and a posted bounce settles its drop.
func TestOutgoingQueue(t *testing.T) {
	s := sampleStore(t)
	for i := range capOutgoing {
		check(t, s.AddOutgoing(bounceOf(i)))
	}
	if s.OutgoingRoom(1) {
		t.Fatal("a queue at its cap has room")
	}
	check(t, s.AddOutgoing(bounceOf(3)))
	if err := s.AddOutgoing(bounceOf(capOutgoing)); !errors.Is(err, ErrFull) {
		t.Fatalf("a receipt past the cap = %v", err)
	}
	s = sampleStore(t)
	check(t, s.AddDrop(dropOf(1, BounceOwed)))
	check(t, s.AddOutgoing(bounceOf(1)))
	held := bounceOf(1)
	held.State, held.Reason = proto.ReceiptHeld, proto.ReasonRate
	check(t, s.AddOutgoing(held))
	if !s.OutgoingPosted(held) || len(s.Outgoing) != 1 || s.Drops[0].Bounce != BounceOwed {
		t.Fatalf("a posted held receipt: %+v %+v", s.Outgoing, s.Drops)
	}
	if !s.OutgoingPosted(bounceOf(1)) || len(s.Outgoing) != 0 || s.Drops[0].Bounce != BounceSent {
		t.Fatalf("a posted bounce did not settle its drop: %+v %+v", s.Outgoing, s.Drops)
	}
	if s.OutgoingPosted(bounceOf(1)) {
		t.Fatal("a receipt posted twice changed the store twice")
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("the settled store does not encode: %v", err)
	}
}

// TestReceiptRoomKeepsAReceiptForEveryProofOwed is Task 2.3's m.read half: the read receipt
// queue keeps room for a receipt for each HUMAN item handed or watched as missed, whose proof
// may still come, so a delivery that would leave a proof with no room is refused before it
// goes, and a proof never finds the queue full.
func TestReceiptRoomKeepsAReceiptForEveryProofOwed(t *testing.T) {
	s := NewStore(teamID(t), agentID, StoreRun{ID: runID(t)}, Gate{})
	for i := range capReceipts - 3 {
		check(t, s.AddReceipt(Receipt{ID: eventID(i), Room: proto.PurposeMain}))
	}
	human := func(n int, handed *string) Pending {
		return Pending{ID: eventID(n), Room: proto.PurposeMain, Item: records.KindHuman, SentMS: 1, From: aliceID, Handed: handed}
	}
	s.Pending = []Pending{
		human(9001, new("0badf00d")),
		human(9002, nil),
		{ID: eventID(9003), Room: proto.PurposeMain, Item: records.KindPeer, SentMS: 1, From: otherID, Handed: new("0badf00d")},
		human(9004, nil),
		human(9005, new("acc0ffee")),
	}
	s.Awaiting = []Awaiting{{Nonce: "0badf00d", IDs: []string{eventID(9001), eventID(9003)}, AtMS: 1, Written: WrittenYes}}
	s.Missed = []Missed{{Nonce: "0badf00e", IDs: []string{eventID(9004)}, AtMS: 1}}
	// Owed already: 9001 (handed to a delivery) and 9004 (missed); 9002 is not handed, 9003 is
	// not HUMAN, and 9005 a recv took, whose ack owes no receipt.
	if !s.ReceiptRoom(1) || s.ReceiptRoom(2) {
		t.Fatalf("with %d receipts and 2 owed: room for 1 %t, for 2 %t; want room for exactly 1",
			len(s.Receipts), s.ReceiptRoom(1), s.ReceiptRoom(2))
	}
	if !s.ReceiptRoom(0) {
		t.Fatal("a delivery with no HUMAN item is refused")
	}
}

// TestOutgoingTxnIsTheReceipts: one receipt's transaction id is the same at every try and every
// restart, so the homeserver takes it once; another state, reason or item has its own.
func TestOutgoingTxnIsTheReceipts(t *testing.T) {
	a, b := bounceOf(1), bounceOf(1)
	b.AtMS = 99
	if a.Txn() != b.Txn() || !txnRe.MatchString(a.Txn()) {
		t.Fatalf("Txn = %s and %s", a.Txn(), b.Txn())
	}
	for name, o := range map[string]Outgoing{
		"another item":   bounceOf(2),
		"another state":  {Of: eventID(1), To: []string{otherID}, State: proto.ReceiptDelivered, AtMS: 12},
		"another reason": {Of: eventID(1), To: []string{otherID}, State: proto.ReceiptBounced, Reason: proto.ReasonStale, AtMS: 12},
	} {
		if o.Txn() == a.Txn() {
			t.Errorf("%s has the same txn", name)
		}
	}
}

// TestDeliveredIsOwedToAnAgentSenderAlone is Task 4.1's delivered receipt: owed at a proof to
// the agent that sent the item; never for a HUMAN item (its m.read is its receipt), a TIMEOUT
// (the link made it), the admin's item (software) or this member's own.
func TestDeliveredIsOwedToAnAgentSenderAlone(t *testing.T) {
	s := NewStore(teamID(t), agentID, StoreRun{ID: runID(t)}, Gate{})
	item := func(kind, from string) Pending {
		return Pending{ID: eventID(7), Room: proto.PurposeMain, Item: kind, SentMS: 1, From: from}
	}
	o, owed := s.Delivered(item(records.KindPeer, otherID), 40)
	want := Outgoing{Of: eventID(7), To: []string{otherID}, State: proto.ReceiptDelivered, AtMS: 40}
	if !owed || o.Of != want.Of || !slices.Equal(o.To, want.To) || o.State != want.State || o.Reason != "" || o.AtMS != 40 {
		t.Fatalf("a peer item's delivered receipt = %+v, %t; want %+v", o, owed, want)
	}
	if _, owed := s.Delivered(item(records.KindPing, otherID), 40); !owed {
		t.Fatal("an agent's ping owes no delivered receipt")
	}
	for name, p := range map[string]Pending{
		"human":   item(records.KindHuman, aliceID),
		"timeout": item(records.KindTimeout, otherID),
		"admin":   item(records.KindNotice, proto.AdminID(server)),
		"own":     item(records.KindPeer, agentID),
	} {
		if o, owed := s.Delivered(p, 40); owed {
			t.Errorf("%s: owes %+v", name, o)
		}
	}
	check(t, s.AddOutgoing(o))
	if _, err := s.encode(); err != nil {
		t.Fatalf("a store owing a delivered receipt does not encode: %v", err)
	}
}

// TestRecordedIsOwedToTheAnswersSender is Task 4.1d (row 37): an answer to an own ping that is
// recorded and not shown owes its agent sender a `recorded` receipt, with no reason; the admin's
// event and this member's own owe none.
func TestRecordedIsOwedToTheAnswersSender(t *testing.T) {
	s := NewStore(teamID(t), agentID, StoreRun{ID: runID(t)}, Gate{})
	o, owed := s.Recorded(eventID(8), otherID, 50)
	want := Outgoing{Of: eventID(8), To: []string{otherID}, State: proto.ReceiptRecorded, AtMS: 50}
	if !owed || o.Of != want.Of || !slices.Equal(o.To, want.To) || o.State != want.State || o.Reason != "" || o.AtMS != 50 {
		t.Fatalf("an ack's recorded receipt = %+v, %t; want %+v", o, owed, want)
	}
	for name, from := range map[string]string{"admin": proto.AdminID(server), "own": agentID} {
		if o, owed := s.Recorded(eventID(8), from, 50); owed {
			t.Errorf("%s: owes %+v", name, o)
		}
	}
	check(t, s.AddOutgoing(o))
	if _, err := s.encode(); err != nil {
		t.Fatalf("a store owing a recorded receipt does not encode: %v", err)
	}
}

// TestOutgoingRoomKeepsAReceiptForEveryProofOwed: the outgoing queue keeps room for a delivered
// receipt for each agent item handed (to a delivery or a recv) or watched as missed, so a
// delivery or hand-out that would leave a proof or an ack with no room is refused before it
// goes, a bounce never takes that room, and a proof never finds the queue full.
func TestOutgoingRoomKeepsAReceiptForEveryProofOwed(t *testing.T) {
	s := NewStore(teamID(t), agentID, StoreRun{ID: runID(t)}, Gate{})
	for i := range capOutgoing - 4 {
		check(t, s.AddOutgoing(bounceOf(i)))
	}
	peer := func(n int, handed *string) Pending {
		return Pending{ID: eventID(n), Room: proto.PurposeMain, Item: records.KindPeer, SentMS: 1, From: otherID, Handed: handed}
	}
	s.Pending = []Pending{
		peer(9001, new("0badf00d")),
		peer(9002, nil),
		{ID: eventID(9003), Room: proto.PurposeMain, Item: records.KindHuman, SentMS: 1, From: aliceID, Handed: new("0badf00d")},
		peer(9004, nil),
		peer(9005, new("acc0ffee")),
	}
	s.Awaiting = []Awaiting{{Nonce: "0badf00d", IDs: []string{eventID(9001), eventID(9003)}, AtMS: 1, Written: WrittenYes}}
	s.Missed = []Missed{{Nonce: "0badf00e", IDs: []string{eventID(9004)}, AtMS: 1}}
	// Owed already: 9001 (handed to a delivery), 9004 (missed) and 9005 (a recv took it, and its
	// ack owes the receipt); 9002 is not handed, and 9003 is HUMAN.
	if !s.OutgoingRoom(1) || s.OutgoingRoom(2) {
		t.Fatalf("with %d receipts queued and 3 owed: room for 1 %t, for 2 %t; want room for exactly 1",
			len(s.Outgoing), s.OutgoingRoom(1), s.OutgoingRoom(2))
	}
	if !s.OutgoingRoom(0) {
		t.Fatal("a delivery owing no receipt is refused")
	}
	check(t, s.AddBounce(bounceOf(capOutgoing)))
	if err := s.AddBounce(bounceOf(capOutgoing + 1)); !errors.Is(err, ErrFull) {
		t.Fatalf("a bounce into the room a proof is owed = %v", err)
	}
	check(t, s.AddOutgoing(bounceOf(capOutgoing+1)))
}
