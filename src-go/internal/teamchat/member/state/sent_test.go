package state

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 C5: an item this member sent is tracked once per addressee, from no receipt to
// the latest receipt its addressee posted.
func TestASentItemIsTrackedOncePerAddressee(t *testing.T) {
	s := sampleStore(t)
	s.AddSent(eventID(30), []string{otherID, aliceID, otherID}, 40)
	got := s.SentOf(eventID(30))
	if len(got) != 2 || got[0].To != otherID || got[1].To != aliceID {
		t.Fatalf("SentOf = %+v, want one row for each distinct addressee in order", got)
	}
	for _, r := range got {
		if r.State != "" || r.Reason != "" || r.StateMS != 0 || r.Fetched || r.AtMS != 40 {
			t.Errorf("a new row = %+v, want no receipt yet, sent at 40", r)
		}
	}
	s.AddSent(eventID(30), []string{otherID}, 41)
	if n := len(s.SentOf(eventID(30))); n != 2 {
		t.Errorf("an item added again has %d rows, want the 2 it had", n)
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("a store tracking a sent item does not encode: %v", err)
	}
}

func TestAHeardReceiptMovesItsRowLatestFirst(t *testing.T) {
	s := sampleStore(t)
	s.AddSent(eventID(30), []string{otherID}, 40)
	steps := []struct {
		r       Heard
		changed bool
		state   string
	}{
		{Heard{Of: eventID(30), From: otherID, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, AtMS: 50}, true, proto.ReceiptHeld},
		{Heard{Of: eventID(30), From: otherID, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, AtMS: 50}, false, proto.ReceiptHeld},
		{Heard{Of: eventID(30), From: otherID, State: proto.ReceiptDelivered, AtMS: 50}, true, proto.ReceiptDelivered},
		{Heard{Of: eventID(30), From: otherID, State: proto.ReceiptHeld, Reason: proto.ReasonMissing, AtMS: 49}, false, proto.ReceiptDelivered},
		{Heard{Of: eventID(30), From: otherID, State: proto.ReceiptHeld, Reason: proto.ReasonMissing, AtMS: 50}, false, proto.ReceiptDelivered},
		{Heard{Of: eventID(30), From: aliceID, State: proto.ReceiptBounced, Reason: proto.ReasonRate, AtMS: 60}, false, proto.ReceiptDelivered},
		{Heard{Of: eventID(31), From: otherID, State: proto.ReceiptBounced, Reason: proto.ReasonRate, AtMS: 60}, false, proto.ReceiptDelivered},
	}
	for i, st := range steps {
		if changed := s.Hear(st.r); changed != st.changed {
			t.Errorf("step %d: Hear(%+v) = %t, want %t", i, st.r, changed, st.changed)
		}
		if got := s.SentOf(eventID(30))[0].State; got != st.state {
			t.Errorf("step %d: the row's state is %q, want %q", i, got, st.state)
		}
	}
	if !s.MarkFetched(eventID(30)) || !s.SentOf(eventID(30))[0].Fetched {
		t.Fatalf("MarkFetched did not mark the row fetched")
	}
	if s.MarkFetched(eventID(30)) {
		t.Errorf("MarkFetched of a fetched row reports a change")
	}
	s.Hear(Heard{Of: eventID(30), From: otherID, State: proto.ReceiptBounced, Reason: proto.ReasonRedacted, AtMS: 70})
	if r := s.SentOf(eventID(30))[0]; r.Fetched || r.State != proto.ReceiptBounced || r.Reason != proto.ReasonRedacted || r.StateMS != 70 {
		t.Errorf("a later receipt = %+v, want bounced(redacted) at 70, not yet fetched", r)
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("a store with heard receipts does not encode: %v", err)
	}
}

// The list is a record, not a queue: past its cap the oldest whole items go, a closed one before
// any still open, and AddSent names each open item it pushed out so the engine can say so.
func TestTheSentListPushesOutWholeItemsClosedFirst(t *testing.T) {
	s := sampleStore(t)
	per := []string{otherID, aliceID}
	items := capSent / len(per)
	for i := range items {
		if out := s.AddSent(eventID(100+i), per, int64(100+i)); len(out) != 0 {
			t.Fatalf("item %d pushed out %v below the cap", i, out)
		}
	}
	closed := eventID(100 + 5)
	for _, to := range per {
		s.Hear(Heard{Of: closed, From: to, State: proto.ReceiptDelivered, AtMS: 500})
	}
	if out := s.AddSent(eventID(5000), per, 5000); len(out) != 0 || len(s.SentOf(closed)) != 0 {
		t.Fatalf("over the cap: pushed out %v and the closed item has %d rows; want the closed item gone, no open one named", out, len(s.SentOf(closed)))
	}
	if out := s.AddSent(eventID(5001), per, 5001); !slices.Equal(out, []string{eventID(100)}) {
		t.Fatalf("over the cap with every item open: pushed out %v, want the oldest, %s", out, eventID(100))
	}
	if len(s.Sent) > capSent {
		t.Errorf("the list holds %d rows, over its cap of %d", len(s.Sent), capSent)
	}
	if _, err := s.encode(); err != nil {
		t.Fatalf("a full sent list does not encode: %v", err)
	}
}

func TestOpenSentIsTheItemsStillWaitingOnAReceipt(t *testing.T) {
	s := sampleStore(t)
	s.AddSent(eventID(30), []string{otherID, aliceID}, 40)
	s.AddSent(eventID(31), []string{otherID}, 45)
	s.Hear(Heard{Of: eventID(31), From: otherID, State: proto.ReceiptRecorded, AtMS: 46})
	s.Hear(Heard{Of: eventID(30), From: otherID, State: proto.ReceiptHeld, Reason: proto.ReasonRate, AtMS: 47})
	open := s.OpenSent()
	if len(open) != 2 || open[0].To != otherID || open[1].To != aliceID || open[0].ID != eventID(30) {
		t.Fatalf("OpenSent = %+v, want item 30's two rows (held, and no receipt)", open)
	}
}

func TestASentRowIsHeldWellFormed(t *testing.T) {
	cases := map[string]func(r *Sent){
		"an id that is not an event id": func(r *Sent) { r.ID = "x" },
		"a to that is no user":          func(r *Sent) { r.To = "nobody" },
		"no receipt with a reason":      func(r *Sent) { r.Reason = proto.ReasonRate },
		"no receipt with a time":        func(r *Sent) { r.StateMS = 3 },
		"no receipt fetched":            func(r *Sent) { r.Fetched = true },
		"a state not of the set":        func(r *Sent) { r.State, r.StateMS = "lost", 3 },
		"held with no reason":           func(r *Sent) { r.State, r.StateMS = proto.ReceiptHeld, 3 },
		"delivered with a reason":       func(r *Sent) { r.State, r.Reason, r.StateMS = proto.ReceiptDelivered, proto.ReasonRate, 3 },
	}
	for name, spoil := range cases {
		s := sampleStore(t)
		s.AddSent(eventID(30), []string{otherID}, 40)
		spoil(&s.Sent[0])
		if _, err := s.encode(); err == nil || !strings.Contains(err.Error(), "a sent entry is not well formed") {
			t.Errorf("%s: encode = %v, want the sent entry refused", name, err)
		}
	}
	s := sampleStore(t)
	s.AddSent(eventID(30), []string{otherID}, 40)
	s.Sent = append(s.Sent, s.Sent[0])
	if _, err := s.encode(); err == nil || !strings.Contains(err.Error(), "the sent list holds an addressee of an item twice") {
		t.Errorf("a row twice: encode = %v, want it refused", err)
	}
}
