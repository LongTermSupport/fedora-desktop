package teamsync

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// newerPing is a ping of a newer major to these ids: no kit of this major decodes it, so every
// member drops it `version`, and only its addressees can read its `to`.
func newerPing(to ...string) map[string]any {
	return map[string]any{"msgtype": "m.notice", "body": "x", "teamchat.ping": map[string]any{"v": 2, "verb": "review", "to": to}}
}

// postedReceipt is the next owed receipt the team reported posted.
func (w *world) postedReceipt(rc *fakeReceipts) state.Outgoing {
	w.t.Helper()
	select {
	case o := <-rc.posted:
		return o
	case <-w.t.Context().Done():
		w.t.Fatal("no owed receipt posted")
	}
	return state.Outgoing{}
}

// receiptSends are the PUTs of a `teamchat.receipt` fakehs received: their paths.
func (w *world) receiptSends() []string {
	var out []string
	for _, r := range w.srv.Requests() {
		if r.Method == http.MethodPut && strings.Contains(r.Path, "/send/m.room.message/") && strings.Contains(r.Path, url.PathEscape(w.roster.Rooms.Reports)) {
			out = append(out, r.Path)
		}
	}
	return out
}

// Task 2.3 of Plan 00267: an owed receipt is posted in the reports room under its own
// transaction id, then reported posted; a refusal (the room not joined yet) keeps it and tries
// again after the team's backoff, never drops it.
func TestAnOwedReceiptIsPostedInTheReportsRoom(t *testing.T) {
	w := newWorld(t)
	rc := newFakeReceipts()
	waits := w.receiptTeam(rc)
	o := state.Outgoing{Of: w.say(peer, newerPing(user(me))), To: []string{user(peer)}, State: proto.ReceiptBounced, Reason: proto.ReasonVersion, AtMS: 1}
	w.srv.Inject(fakehs.Fault{Method: http.MethodPut, Path: "/send/", Status: http.StatusForbidden})
	rc.owe(o)
	d := <-waits
	rc.mu.Lock()
	owed := len(rc.owed)
	rc.mu.Unlock()
	if owed != 1 {
		t.Fatal("a refused receipt was dropped")
	}
	w.clk.Advance(d)
	if got := w.postedReceipt(rc); got.Txn() != o.Txn() {
		t.Fatalf("posted %+v", got)
	}
	sends := w.receiptSends()
	if len(sends) == 0 || !strings.HasSuffix(sends[len(sends)-1], "/"+o.Txn()) {
		t.Fatalf("receipt sends %v, want the last under txn %s", sends, o.Txn())
	}
}

// Tasks 2.1 and 2.2 of Plan 00267: an event this member drops or loses that was addressed to it
// is written to the drop ledger with its bounce queued, in the batch that judged it; one
// addressed to another member, or that names nobody readably (the coordinator's to bounce), is
// only counted.
func TestAnAddressedDropIsLedgeredWithItsBounce(t *testing.T) {
	w := newWorld(t)
	r := w.start()
	w.batch()
	r.poll(t)
	id := w.say(peer, newerPing(user(me)))
	b := w.batch()
	wantDrop := state.Drop{ID: id, Room: proto.PurposeMain, From: user(peer), Reason: proto.ReasonVersion, Bounce: state.BounceOwed}
	if len(b.Drops) != 1 || len(b.Bounces) != 1 {
		t.Fatalf("batch drops %+v bounces %+v: want one each", b.Drops, b.Bounces)
	}
	got := b.Drops[0]
	got.SentMS, got.AtMS = 0, 0
	if got != wantDrop || b.Drops[0].SentMS <= 0 || b.Drops[0].AtMS <= 0 {
		t.Errorf("drop %+v, want %+v with its times", b.Drops[0], wantDrop)
	}
	o := b.Bounces[0]
	if o.Of != id || !slices.Equal(o.To, []string{user(peer)}) || o.State != proto.ReceiptBounced || o.Reason != proto.ReasonVersion || o.AtMS != b.Drops[0].AtMS {
		t.Errorf("bounce %+v", o)
	}
	r.poll(t)
	for name, content := range map[string]map[string]any{
		"to another member":  newerPing(user(coord)),
		"no readable to":     human("plain text from an agent", user(me)),
		"a human, not to me": human("", user(peer)),
	} {
		w.say(peer, content)
		if b := w.batch(); len(b.Drops) != 0 || len(b.Bounces) != 0 {
			t.Errorf("%s: batch drops %+v bounces %+v, want none", name, b.Drops, b.Bounces)
		}
		r.poll(t)
	}
	w.say(alice, human("", user(me)))
	if b := w.batch(); len(b.Drops) != 1 || b.Drops[0].Reason != proto.IgnoreEmpty || len(b.Bounces) != 1 || b.Bounces[0].To[0] != user(alice) {
		t.Errorf("an empty human post to me: drops %+v bounces %+v counts %+v items %d", b.Drops, b.Bounces, b.Counts, len(b.Items))
	}
}
