package teamsync

import (
	"errors"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// gated runs tm with every long-poll held until the test lets it go, so
// what the test posts in between comes as one answer. The first answer (SY1) is taken.
func (w *world) gated(tm *Team) (*running, func()) {
	w.t.Helper()
	gate := make(chan struct{})
	tm.onPoll = func(string) {
		select {
		case <-gate:
		case <-w.t.Context().Done():
		}
	}
	r := w.startTeam(tm)
	w.batch()
	return r, func() {
		gate <- struct{}{}
		r.poll(w.t)
	}
}

func (w *world) peerTexts(n int) {
	w.t.Helper()
	for range n {
		w.agentText(peer, "flooding", user(me))
	}
}

// heldItems are a batch's items held for why, by their not-before times.
func heldItems(b team.Batch, why string) []int64 {
	var out []int64
	for _, it := range b.Items {
		if it.Pending.HeldWhy == why {
			out = append(out, it.Pending.NotBefore)
		}
	}
	return out
}

// T19 (B 2.7.3, 15b) with Plan 00267 C4: an agent's 11th PEER item within 600 s is one in the
// batch's HeldBack and enters pending held for the budget until the window's next free time,
// never lost; the window slides on the clock, so the item after it is not held; a human's items
// are never held back. Each agent item carries the rate bounce it becomes should pending's agent
// share be full; a human's carries none.
func TestAFloodingPeerIsHeldBack(t *testing.T) {
	w := newWorld(t)
	_, release := w.gated(w.newTeam())
	start := w.clk.WallMS()
	w.peerTexts(11)
	for range 11 {
		w.say(alice, human("from a human", user(me)))
	}
	release()
	b := w.batch()
	if len(b.Items) != 22 || b.HeldBack[user(peer)] != 1 || len(b.HeldBack) != 1 {
		t.Fatalf("items %d, held back %v", len(b.Items), b.HeldBack)
	}
	if held := heldItems(b, proto.ReasonBudget); len(held) != 1 || held[0] != start+proto.DeliveryWindowMs {
		t.Fatalf("held for the budget %v, want one until %d", held, start+proto.DeliveryWindowMs)
	}
	for _, it := range b.Items {
		human := it.Verdict.Kind == proto.KindHuman
		if o := it.Overflow; human != (o == nil) || o != nil && (o.Drop.Reason != proto.ReasonRate || o.Bounce.Reason != proto.ReasonRate || o.Drop.ID != it.Pending.ID) {
			t.Fatalf("item %s (%s): overflow %+v; want a rate bounce on an agent item alone", it.Pending.ID, it.Verdict.Kind, o)
		}
	}
	w.clk.StepWall(300_000)
	w.peerTexts(1)
	release()
	if b := w.batch(); len(b.Items) != 1 || b.HeldBack[user(peer)] != 1 || len(heldItems(b, proto.ReasonBudget)) != 1 {
		t.Fatalf("within the window: items %d, held back %v", len(b.Items), b.HeldBack)
	}
	w.clk.StepWall(300_000)
	w.peerTexts(1)
	release()
	if b := w.batch(); len(b.Items) != 1 || len(b.HeldBack) != 0 || len(heldItems(b, proto.ReasonBudget)) != 0 {
		t.Fatalf("past the window: items %d, held back %v", len(b.Items), b.HeldBack)
	}
}

// 15c: the window is committed only once the answer is persisted, as flood is, so an answer
// whose store write failed counts nothing, and judged again it admits the same items.
func TestADiscardedAnswerCountsNothingInTheBudget(t *testing.T) {
	w := newWorld(t)
	r, release := w.held(w.newTeam())
	failed := false
	w.eng.setPersistErr(func(team.Batch) error {
		if !failed {
			failed = true
			return errors.New("disk full")
		}
		return nil
	})
	w.peerTexts(10)
	release()
	w.clk.Advance(r.wait(t))
	if b := w.batch(); len(b.Items) != 10 || len(b.HeldBack) != 0 {
		t.Fatalf("items %d, held back %v", len(b.Items), b.HeldBack)
	}
}

// 15b, 15c: HUMAN, TIMEOUT, the admin's and carried items are never held back; a member's
// NOTICE and PING are, as PEER is.
func TestBudgeted(t *testing.T) {
	agentV := func(kind string) proto.Verdict {
		return proto.Verdict{Outcome: proto.Deliver, Kind: kind, Class: proto.SenderWorker}
	}
	carried := agentV(proto.KindNotice)
	carried.Carried = true
	admin := agentV(proto.KindNotice)
	admin.Class = proto.SenderAdmin
	human := agentV(proto.KindHuman)
	human.Class = proto.SenderHuman
	for name, c := range map[string]struct {
		v    proto.Verdict
		want bool
	}{
		"peer": {agentV(proto.KindPeer), true}, "ping": {agentV(proto.KindPing), true},
		"notice": {agentV(proto.KindNotice), true}, "timeout": {agentV(proto.KindTimeout), false},
		"carried": {carried, false}, "admin": {admin, false}, "human": {human, false},
	} {
		if got := budgeted(c.v); got != c.want {
			t.Errorf("%s: budgeted %v", name, got)
		}
	}
}

// The judging seam's verdicts: eleven carried NOTICEs from a worker are all admitted.
func TestCarriedItemsAreNeverHeldBack(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	tm.judge = func(j proto.Judge, v proto.Value) proto.Verdict {
		got := j.Judge(v)
		if got.Outcome == proto.Deliver {
			got.Kind, got.Carried = proto.KindNotice, true
		}
		return got
	}
	_, release := w.held(tm)
	w.peerTexts(11)
	release()
	if b := w.batch(); len(b.Items) != 11 || len(b.HeldBack) != 0 {
		t.Fatalf("items %d, held back %v", len(b.Items), b.HeldBack)
	}
}

// Plan 00267 C4: an item rule 10 held for rate enters pending held until the time its verdict
// gives; the budget, which holds a later time, holds it for the budget instead.
func TestAnItemHeldForRateEntersPendingHeld(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	start := w.clk.WallMS()
	tm.judge = func(j proto.Judge, v proto.Value) proto.Verdict {
		got := j.Judge(v)
		if got.Outcome == proto.Deliver {
			got.NotBefore, got.HeldWhy, got.Late = start+5, proto.ReasonRate, true
		}
		return got
	}
	_, release := w.held(tm)
	w.peerTexts(11)
	release()
	b := w.batch()
	if rate := heldItems(b, proto.ReasonRate); len(rate) != 10 || rate[0] != start+5 {
		t.Fatalf("held for rate %v, want ten until %d", rate, start+5)
	}
	if budget := heldItems(b, proto.ReasonBudget); len(budget) != 1 || budget[0] != start+proto.DeliveryWindowMs {
		t.Fatalf("held for the budget %v, want the eleventh until %d", budget, start+proto.DeliveryWindowMs)
	}
	// Task 3.2: a verdict's late mark goes with its item.
	if slices.ContainsFunc(b.Items, func(it team.Item) bool { return !it.Pending.Late }) {
		t.Fatal("an item judged late entered pending not marked late")
	}
}
