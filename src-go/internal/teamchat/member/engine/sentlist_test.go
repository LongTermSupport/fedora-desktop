package engine

import (
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// openNow is whether team t has a send OpenSent reads for.
func (w *world) openNow(t paths.TeamID) bool {
	since, open, changed := w.e.OpenSent(t)
	if open && (since <= 0 || changed == nil) {
		w.t.Fatalf("OpenSent is open since %d with a channel %v", since, changed)
	}
	return open
}

// Plan 00267 C5: a posted say or ping in main is tracked once per member it names, for the
// receipts its addressees post; a human, who posts none, is not tracked, and the coordinator a
// worker's say to a human copies is.
func TestAPostedSendIsTrackedPerMemberAddressee(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2", "alice"))
	s := w.store(ops)
	rows := s.SentOf(id)
	if len(rows) != 2 || rows[0].To != agent(ops, 2) || rows[1].To != agent(ops, 3) || rows[0].State != "" || rows[1].State != "" {
		t.Fatalf("sent rows %+v, want open rows for repo.2 and the coordinator, repo.3", rows)
	}
	since, open, changed := w.e.OpenSent(ops)
	if !open || since != rows[0].AtMS || changed == nil {
		t.Fatalf("OpenSent = %d, %t; want open since the send at %d", since, open, rows[0].AtMS)
	}
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{
		{Of: id, From: agent(ops, 2), State: proto.ReceiptDelivered, AtMS: rows[0].AtMS + 1},
		{Of: id, From: agent(ops, 3), State: proto.ReceiptRecorded, AtMS: rows[0].AtMS + 1},
	}))
	select {
	case <-changed:
	default:
		t.Fatal("a heard receipt did not tell the receipt waiters")
	}
	s = w.store(ops)
	if got := s.SentOf(id)[0]; got.State != proto.ReceiptDelivered || got.Fetched {
		t.Fatalf("after its receipt the row is %+v, want delivered, not fetched", got)
	}
	if w.openNow(ops) {
		t.Fatal("a delivered send is still open")
	}
}

// Plan 00267 C5: a send older than openReadMS is not read for on the clock; status reads for it
// on demand.
func TestAnOldOpenSendIsNotReadOnTheClock(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	posted(t, w.say(&ops, "hello", "repo.2"))
	if !w.openNow(ops) {
		t.Fatal("a new send is not open")
	}
	w.clk.Advance(time.Duration(openReadMS+1) * time.Millisecond)
	if w.openNow(ops) {
		t.Fatal("a send past openReadMS is read on the clock")
	}
}
