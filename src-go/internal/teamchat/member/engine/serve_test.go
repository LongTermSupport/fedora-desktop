package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/leakcheck"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

func TestVerifyResolvesItsTeamAndAsksIt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, dev := tid(t, "ops"), tid(t, "dev")
	w.held(ops)
	f := w.held(dev)
	w.persist(dev, humanItem(dev, 5, 5, "x"))
	f.mu.Lock()
	f.verified = records.Verified{Team: dev, ID: evID(5)}
	f.mu.Unlock()
	// The store that knows the event id names the team.
	d, out := w.serve(t.Context(), wire.OpVerify, wire.VerifyArgs{ID: evID(5)})
	if d != (wire.Done{}) || out.kinds() != "verified" || out.flushes != 1 {
		t.Fatalf("verify = %+v %s", d, out.kinds())
	}
	// Two teams and no clue is a usage error.
	if d := w.done(wire.OpVerify, wire.VerifyArgs{ID: evID(6)}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("verify of an unknown id = %+v", d)
	}
	f.mu.Lock()
	f.verifyErr = context.DeadlineExceeded
	f.mu.Unlock()
	if d := w.done(wire.OpVerify, wire.VerifyArgs{Team: &dev, ID: evID(5)}); d.Error == nil || d.Error.Code != exits.CodeTimedOut {
		t.Fatalf("verify past its deadline = %+v", d)
	}
	f.mu.Lock()
	f.verifyErr = exits.New(exits.CodeNotFound, &dev, "no event {}", exits.Name("x"))
	f.mu.Unlock()
	if d := w.done(wire.OpVerify, wire.VerifyArgs{Team: &dev, ID: evID(5)}); d.Error == nil || d.Error.Code != exits.CodeNotFound {
		t.Fatalf("verify of a missing event = %+v", d)
	}
	f.mu.Lock()
	f.verifyErr = nil
	f.mu.Unlock()
	for name, out := range map[string]*recorder{"record": {err: errors.New("x")}, "flush": {flushErr: errors.New("x")}} {
		raw := []byte(`{"team":"dev","id":"` + evID(5) + `","room":null}`)
		if d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpVerify, Args: raw}, out); d.Exit != 1 {
			t.Fatalf("%s: verify on a closed connection = %+v", name, d)
		}
	}
	other := tid(t, "qa")
	if d := w.done(wire.OpVerify, wire.VerifyArgs{Team: &other, ID: evID(5)}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("verify --team of a team not held = %+v", d)
	}
}

func TestHistoryReadsTheTeamsRoom(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.held(ops)
	f.mu.Lock()
	f.history = []records.Record{
		records.History{Team: ops, Dir: "back", Item: records.Peer{Team: ops, ID: evID(1)}},
		records.History{Team: ops, Dir: "back", Item: records.Peer{Team: ops, ID: evID(2)}},
	}
	f.mu.Unlock()
	d, out := w.serve(t.Context(), wire.OpHistory, wire.HistoryArgs{Room: proto.PurposeMain, Limit: 2})
	if d != (wire.Done{}) || out.kinds() != "history,history" || out.flushes != 1 {
		t.Fatalf("history = %+v %s", d, out.kinds())
	}
	for _, limit := range []int{0, 101} {
		if d := w.done(wire.OpHistory, wire.HistoryArgs{Room: proto.PurposeMain, Limit: limit}); d.Exit != int(exits.ExitUsage) {
			t.Fatalf("history --limit %d = %+v", limit, d)
		}
	}
	for name, out := range map[string]*recorder{"record": {err: errors.New("x")}, "flush": {flushErr: errors.New("x")}} {
		raw := []byte(`{"team":null,"room":"main","limit":5}`)
		if d := w.e.Serve(t.Context(), wire.Request{Op: wire.OpHistory, Args: raw}, out); d.Exit != 1 {
			t.Fatalf("%s: history on a closed connection = %+v", name, d)
		}
	}
	f.mu.Lock()
	f.historyErr = context.Canceled
	f.mu.Unlock()
	if d := w.done(wire.OpHistory, wire.HistoryArgs{Room: proto.PurposeMain, Limit: 5}); d.Error == nil || d.Error.Code != exits.CodeTimedOut {
		t.Fatalf("history past its deadline = %+v", d)
	}
	check(t, w.e.Shutdown(t.Context()))
	if d := w.done(wire.OpHistory, wire.HistoryArgs{Room: proto.PurposeMain, Limit: 5}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("history with no team = %+v", d)
	}
}

// R81: a window is passed to the team as asked, --limit up to 1000 in it; a window that ends
// before it starts, or an --until with no --since, is a usage error before the team is asked.
func TestHistoryWindowArguments(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.held(ops)
	f.mu.Lock()
	f.history = []records.Record{records.Window{Team: ops, Room: proto.PurposeMain, SinceMS: 5, UntilMS: 9}}
	f.mu.Unlock()
	d, out := w.serve(t.Context(), wire.OpHistory, wire.HistoryArgs{Room: proto.PurposeMain, Limit: 1000, SinceMS: 5, UntilMS: 9, Shape: true})
	if d != (wire.Done{}) || out.kinds() != "window" {
		t.Fatalf("a window = %+v %s", d, out.kinds())
	}
	f.mu.Lock()
	q := f.historyQuery
	f.mu.Unlock()
	if q != (team.HistoryQuery{Room: proto.PurposeMain, Limit: 1000, SinceMS: 5, UntilMS: 9, Shape: true}) {
		t.Errorf("the team was asked %+v", q)
	}
	for name, a := range map[string]wire.HistoryArgs{
		"limit 1001":         {Room: proto.PurposeMain, Limit: 1001, SinceMS: 5, UntilMS: 9},
		"until before since": {Room: proto.PurposeMain, Limit: 5, SinceMS: 9, UntilMS: 5},
		"until alone":        {Room: proto.PurposeMain, Limit: 5, UntilMS: 9},
		"since negative":     {Room: proto.PurposeMain, Limit: 5, SinceMS: -1, UntilMS: 9},
	} {
		if d := w.done(wire.OpHistory, a); d.Exit != int(exits.ExitUsage) {
			t.Errorf("%s = %+v", name, d)
		}
	}
}

func TestServeRefusesBadArgumentsAndUnbuiltOps(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	for _, op := range []string{
		wire.OpRecv, wire.OpWait, wire.OpVerify, wire.OpHistory, wire.OpAskHuman, wire.OpThread, wire.OpClose,
		wire.OpRetitle, wire.OpBump, wire.OpQuestions,
	} {
		d := w.e.Serve(t.Context(), wire.Request{Op: op, Args: []byte(`{"nope":1}`)}, &recorder{})
		if d.Error == nil || d.Error.Code != exits.CodeSchema {
			t.Fatalf("%s with bad arguments = %+v", op, d)
		}
	}
	if d := w.e.Serve(t.Context(), wire.Request{Op: "no-such-op"}, &recorder{}); d.Error == nil || d.Error.Code != exits.CodeInternal {
		t.Fatalf("an unbuilt op = %+v", d)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, req := range endedRequests() {
		if d := w.e.Serve(ctx, req, &recorder{}); d.Exit != int(exits.ExitTimedOut) || d.Error == nil || d.Error.Code != exits.CodeTimedOut {
			t.Fatalf("%s on an ended context = %+v", req.Op, d)
		}
	}
}

// endedRequests are a request of every op Serve answers that reaches the state goroutine.
func endedRequests() []wire.Request {
	text := "x"
	return []wire.Request{
		{Op: wire.OpStatus, Args: []byte(`{"team":null}`)},
		{Op: wire.OpInbox, Args: []byte(`{"team":null}`)},
		{Op: wire.OpRecv, Args: []byte(`{"team":null}`)},
		{Op: wire.OpWait, Args: []byte(`{"team":null,"timeout_s":1}`)},
		{Op: wire.OpVerify, Args: []byte(`{"team":null,"id":"x","room":null}`)},
		{Op: wire.OpHistory, Args: []byte(`{"team":null,"room":"main","limit":5}`)},
		{Op: wire.OpSay, Args: []byte(`{"team":null,"to":["alice"],"to_coordinator":false,"wait_contact":false}`), Stdin: &text},
		{Op: wire.OpPing, Args: []byte(`{"team":null,"verb":"review","ref":null,"to":["alice"],"to_coordinator":false,"branch":null}`)},
		{Op: wire.OpReply, Args: []byte(`{"team":null,"id":"x","verb":null,"ref":null,"to_coordinator":false}`), Stdin: &text},
	}
}

// Issue 160: under CPU starvation the state goroutine does not take a request's step before the
// request's deadline. That end is the request's bound expiring, 4 timed-out, never 1 internal
// ("the link failed inside"). The state goroutine is held here, and the deadline ends only once
// the request is blocked waiting for it (leakcheck.Drive's step), so no CPU load is needed.
func TestARequestWhoseStepTheStateGoroutineDoesNotTakeTimesOut(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	w.held(tid(t, "ops"))
	for _, req := range endedRequests() {
		entered, release, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			held <- w.e.do(t.Context(), func() {
				close(entered)
				<-release
			})
		}()
		<-entered
		ctx, cancel := context.WithCancel(t.Context())
		got := make(chan wire.Done, 1)
		go func() { got <- w.e.Serve(ctx, req, &recorder{}) }()
		var d wire.Done
		leakcheck.Drive(t, func() bool {
			select {
			case d = <-got:
				return true
			default:
				return false
			}
		}, cancel)
		cancel()
		close(release)
		check(t, <-held)
		if d.Exit != int(exits.ExitTimedOut) || d.Error == nil || d.Error.Code != exits.CodeTimedOut {
			t.Errorf("%s whose step the state goroutine did not take = %+v", req.Op, d)
		}
	}
}

// doneOf and internal are the one sink of a request's failure: a context's end reaching either is
// the request's bound expiring, never a failure inside the link.
func TestAContextsEndIsNeverInternal(t *testing.T) {
	for _, err := range []error{context.Canceled, context.DeadlineExceeded, fmt.Errorf("a step: %w", context.Canceled)} {
		for name, d := range map[string]wire.Done{"doneOf": doneOf(err), "internal": internal(err)} {
			if d.Exit != int(exits.ExitTimedOut) || d.Error == nil || d.Error.Code != exits.CodeTimedOut || d.Error.Team != nil {
				t.Fatalf("%s(%v) = %+v", name, err, d)
			}
		}
	}
	if d := internal(errors.New("x")); d.Exit != int(exits.ExitInternal) {
		t.Fatalf("internal of another error = %+v", d)
	}
}

func TestPersistAddsEachItemOnceAppliesRedactionsAndFloors(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	w.persist(ops, humanItem(ops, 1, 1, "a"), humanItem(ops, 2, 2, "b"))
	d := w.done(wire.OpRecv, wire.TeamsArgs{})
	check(t, w.e.Ack(t.Context(), d.Ack))
	w.persistBatch(team.Batch{
		Team: ops, NextBatch: "s2", RestoreEpoch: 3, Floors: map[string]state.Floor{proto.PurposeQuestions: {MS: 9}},
		Items:   []team.Item{humanItem(ops, 1, 1, "again"), humanItem(ops, 3, 3, "c"), humanItem(ops, 4, 4, "d"), humanItem(ops, 4, 4, "d")},
		Redacts: []string{evID(3)},
	})
	s := w.store(ops)
	if len(s.Pending) != 1 || s.Pending[0].ID != evID(4) || s.Sync.NextBatch != "s2" || s.Sync.RestoreEpoch != 3 ||
		s.Sync.FloorMS[proto.PurposeQuestions] != 9 {
		t.Fatalf("the store = %+v %+v", s.Pending, s.Sync)
	}
	var known bool
	w.local(func() { _, known = w.e.teams[ops].content[evID(3)] })
	if known {
		t.Fatal("a redacted item's content is still in memory")
	}
}

// B 2.3.2: a room's floor is just below the oldest item the store owes there, so every owed item
// is newer than its floor and a restart restores it (B44); with none owed it is the high-water.
func TestPersistFloorsSitBelowTheOldestOwedItem(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	floor, err := w.e.Persist(t.Context(), team.Batch{
		Team: ops, NextBatch: "s1", Floors: map[string]state.Floor{proto.PurposeMain: {MS: 300}},
		Items: []team.Item{humanItem(ops, 2, 200, "b"), humanItem(ops, 1, 100, "a")},
	})
	check(t, err)
	if !floor.Equal(state.Before(100)) {
		t.Fatalf("Persist's floor = %+v, not the store's, below 100", floor)
	}
	if got, _ := w.store(ops).Sync.Floor(proto.PurposeMain); !got.Equal(state.Before(100)) {
		t.Fatalf("the floor with items owed = %+v", got)
	}
	d := w.done(wire.OpRecv, wire.TeamsArgs{})
	check(t, w.e.Ack(t.Context(), d.Ack))
	floor, err = w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s2", Floors: map[string]state.Floor{proto.PurposeMain: {MS: 500}}})
	check(t, err)
	if floor.MS != 500 {
		t.Fatalf("Persist's floor with none owed = %+v", floor)
	}
	if got := w.store(ops).Sync.FloorMS[proto.PurposeMain]; got != 500 {
		t.Fatalf("the floor with none owed = %d", got)
	}
}

func TestAFullPendingListRefusesTheWholeBatch(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	batch := make([]team.Item, 0, 1793)
	for i := 1; i <= 1793; i++ {
		it := humanItem(ops, i, int64(i), "")
		it.Pending.Item, it.Verdict.Content.Body = records.KindPeer, "x"
		it.Pending.From = agent(ops, 2)
		batch = append(batch, it)
	}
	_, err := w.e.Persist(t.Context(), team.Batch{Team: ops, Items: batch, Counts: team.Counts{Ignored: 1}})
	if err == nil {
		t.Fatal("a batch past the cap was persisted")
	}
	if len(w.store(ops).Pending) != 0 {
		t.Fatal("part of a refused batch was kept")
	}
	var counts team.Counts
	w.local(func() { counts = w.e.teams[ops].counts })
	if counts.Ignored != 0 {
		t.Fatal("a refused batch's counts were kept")
	}
}

// Plan 00267 C2, C6: a batch's bounce is listed in the drop ledger and owes its sender one
// bounced receipt; the same event bounced again adds neither. A batch owing more receipts than
// the queue holds is refused, so its position is not taken and it is fetched again, but the part
// that fits is written (Plan 00267 finding #3), so each fetch again advances by the room the
// queue's posts have made, and the batch is taken whole once the rest fits.
func TestABouncedDropIsLedgeredAndOwedOnce(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	bounce := team.Bounce{ID: evID(1), Room: proto.PurposeMain, From: agent(ops, 2), Reason: proto.ReasonVerb, SentMS: 100}
	for range 2 {
		_, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s1", Bounces: []team.Bounce{bounce}})
		check(t, err)
	}
	s := w.store(ops)
	wantDropped := []state.Dropped{{ID: evID(1), Room: proto.PurposeMain, From: agent(ops, 2), SentMS: 100, AtMS: startWall, Reason: proto.ReasonVerb}}
	wantOwed := []state.Owed{{Of: evID(1), To: agent(ops, 2), State: proto.ReceiptBounced, Reason: proto.ReasonVerb, AtMS: startWall}}
	if !slices.Equal(s.Dropped, wantDropped) || !slices.Equal(s.Owed, wantOwed) {
		t.Fatalf("after the bounce twice: dropped %+v, owed %+v; want %+v and %+v", s.Dropped, s.Owed, wantDropped, wantOwed)
	}
	many := make([]team.Bounce, 0, 300)
	for i := 2; i < 302; i++ {
		b := bounce
		b.ID = evID(i)
		many = append(many, b)
	}
	batch := team.Batch{Team: ops, NextBatch: "s2", Bounces: many}
	if _, err := w.e.Persist(t.Context(), batch); !errors.Is(err, state.ErrFull) {
		t.Fatalf("a batch owing more receipts than the queue holds: %v, want the queue's refusal", err)
	}
	if s := w.store(ops); len(s.Dropped) != 256 || len(s.Owed) != 256 || s.Sync.NextBatch != "s1" {
		t.Fatalf("the refused batch's part that fits: %d dropped, %d owed, next batch %q; want 256, 256, s1", len(s.Dropped), len(s.Owed), s.Sync.NextBatch)
	}
	w.postOwed(ops)
	if _, err := w.e.Persist(t.Context(), batch); err != nil {
		t.Fatalf("the batch fetched again once the queue's posts made room: %v", err)
	}
	if s := w.store(ops); len(s.Dropped) != 301 || len(s.Owed) != 45 || s.Sync.NextBatch != "s2" {
		t.Fatalf("the batch taken whole: %d dropped, %d owed, next batch %q; want 301, 45, s2", len(s.Dropped), len(s.Owed), s.Sync.NextBatch)
	}
}

// Plan 00267 review of fix 03: an event in the drop ledger, its bounce owed, is not added to
// pending when a batch brings it again (the batch fetched again after its part that fits was
// written, with room in the agent share by then), so its sender is never told both bounced and
// delivered.
func TestADroppedEventFetchedAgainIsNotDelivered(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	x := team.Bounce{ID: evID(1), Room: proto.PurposeMain, From: agent(ops, 2), Reason: proto.ReasonRate, SentMS: 1}
	_, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s1", Bounces: []team.Bounce{x}})
	check(t, err)
	w.persist(ops, peerItem(ops, 1, 1, "x"))
	if s := w.store(ops); len(s.Pending) != 0 || len(s.Dropped) != 1 {
		t.Fatalf("a dropped event fetched again: pending %+v, dropped %+v", s.Pending, s.Dropped)
	}
}

// postOwed is every receipt the store owes posted: the owed sender's OwedSent for each.
func (w *world) postOwed(id paths.TeamID) {
	w.t.Helper()
	for _, o := range w.store(id).Owed {
		check(w.t, w.e.OwedSent(w.t.Context(), id, o))
	}
}

// Plan 00267 finding #3: one batch of more held agent items than the receipt queue holds, as a
// flood filled back after a gap brings, is not refused on every fetch: the items that fit are
// written, held, each owing its held receipt, and the batch advances once those are posted.
func TestABatchOfMoreHeldItemsThanTheQueueHoldsAdvances(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	items := make([]team.Item, 0, 300)
	for i := 1; i <= 300; i++ {
		it := peerItem(ops, i, int64(i), "x")
		it.Pending.NotBefore, it.Held = startWall+proto.DeliveryWindowMs, proto.ReasonBudget
		items = append(items, it)
	}
	batch := team.Batch{Team: ops, NextBatch: "s2", Items: items, Gap: true}
	before := w.store(ops).Sync.NextBatch
	_, err := w.e.Persist(t.Context(), batch)
	if !errors.Is(err, state.ErrFull) {
		t.Fatalf("a batch owing more held receipts than the queue holds: %v, want the queue's refusal", err)
	}
	// The refusal names the part written, so its judging's slots can be kept for that part.
	var part *team.PartWritten
	if !errors.As(err, &part) || len(part.IDs) != 256 || part.IDs[0] != evID(1) || part.IDs[255] != evID(256) {
		t.Fatalf("the refusal names the part written: %v", err)
	}
	s := w.store(ops)
	if len(s.Pending) != 256 || len(s.Owed) != 256 || s.Sync.NextBatch != before || s.Pending[255].ID != evID(256) {
		t.Fatalf("the refused batch's part that fits: %d pending, %d owed, next batch %q", len(s.Pending), len(s.Owed), s.Sync.NextBatch)
	}
	w.postOwed(ops)
	if _, err := w.e.Persist(t.Context(), batch); err != nil {
		t.Fatalf("the batch fetched again once the queue's posts made room: %v", err)
	}
	if s := w.store(ops); len(s.Pending) != 300 || len(s.Owed) != 44 || s.Sync.NextBatch != "s2" {
		t.Fatalf("the batch taken whole: %d pending, %d owed, next batch %q", len(s.Pending), len(s.Owed), s.Sync.NextBatch)
	}
}

// The part a refused batch wrote names only what the batch's next fetch sees as taken (pending
// or delivered), whose slots the judging keeps: a bounce written with it is judged again on that
// fetch, and takes its slot again there, so naming it would book its slot twice.
func TestAPartWrittenNamesOnlyTheItemsTheNextFetchSees(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	items := make([]team.Item, 0, 300)
	for i := 2; i <= 301; i++ {
		it := peerItem(ops, i, int64(i), "x")
		it.Pending.NotBefore, it.Held = startWall+proto.DeliveryWindowMs, proto.ReasonBudget
		items = append(items, it)
	}
	bounce := team.Bounce{ID: evID(1), Room: proto.PurposeMain, From: agent(ops, 2), Reason: proto.ReasonRate, SentMS: 1}
	_, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s2", Items: items, Bounces: []team.Bounce{bounce}})
	var part *team.PartWritten
	if !errors.As(err, &part) {
		t.Fatalf("a batch owing more than the queue holds: %v, want a part written", err)
	}
	if s := w.store(ops); len(s.Dropped) != 1 || s.Dropped[0].ID != evID(1) {
		t.Fatalf("the bounce was not written with the part: %+v", s.Dropped)
	}
	if slices.Contains(part.IDs, evID(1)) || len(part.IDs) != 255 || part.IDs[0] != evID(2) {
		t.Fatalf("the part named %d ids, from %s; want the 255 items pending, not the bounce", len(part.IDs), part.IDs[0])
	}
}

func testNamer(ops paths.TeamID) namer {
	server := paths.ServerName(ops)
	return namer{server: server, verified: true, roster: proto.Roster{Members: map[string]proto.RosterMember{
		agent(ops, 1): {}, "@repo.1+other.podman:" + server: {}, agent(ops, 3): {},
	}}}
}

func TestTheShortFromIsUniqueInTheVerifiedRoster(t *testing.T) {
	ops := tid(t, "ops")
	server := paths.ServerName(ops)
	n := testNamer(ops)
	for id, want := range map[string]string{
		agent(ops, 3):      "repo.3",
		agent(ops, 1):      "repo.1+site.podman",
		"@admin:" + server: "admin",
		"@x:elsewhere":     "@x:elsewhere",
	} {
		if got := n.name(id); got != want {
			t.Errorf("name(%s) = %q, want %q", id, got, want)
		}
	}
	if got := (namer{server: server}).name(agent(ops, 3)); got != "repo.3+site.podman" {
		t.Fatalf("an unverified roster's agent = %q", got)
	}
}

func TestAPeerRendersItsTextOrBody(t *testing.T) {
	ops := tid(t, "ops")
	p := state.Pending{ID: evID(1), Room: proto.PurposeMain, Item: records.KindPeer, SentMS: 1, From: agent(ops, 3), Restored: true}
	peer := proto.Verdict{Content: proto.Content{Body: "body"}}
	if r, ok := itemRecord(ops, p, peer, team.InQuestion{}, testNamer(ops), nil).(records.Peer); !ok || r.Text != "body" || !r.Restored {
		t.Fatalf("peer = %+v", r)
	}
	peer.Content.Text.Text = "text"
	if r, ok := itemRecord(ops, p, peer, team.InQuestion{}, testNamer(ops), nil).(records.Peer); !ok || r.Text != "text" {
		t.Fatalf("peer with a text = %+v", r)
	}
}

func TestAPingRendersItsTrustAndAnswer(t *testing.T) {
	ops := tid(t, "ops")
	p := state.Pending{ID: evID(1), Room: proto.PurposeMain, Item: records.KindPing, SentMS: 1, From: agent(ops, 3)}
	ping := proto.Verdict{Content: proto.Content{Ping: proto.Ping{Verb: "review", Ref: "pr:1"}}}
	if r, ok := itemRecord(ops, p, ping, team.InQuestion{}, testNamer(ops), nil).(records.Ping); !ok || r.Trust != "-" || r.Re != nil || *r.Ref != "pr:1" {
		t.Fatalf("ping = %+v", r)
	}
	ping.Forge, ping.Answer = &proto.ForgeCheck{}, &proto.Answer{Ping: evID(9)}
	if r, ok := itemRecord(ops, p, ping, team.InQuestion{}, testNamer(ops), nil).(records.Ping); !ok || r.Trust != proto.TrustTrusted || *r.Re != evID(9) {
		t.Fatalf("an answer = %+v", r)
	}
}

func TestANoticeRendersWhatItCarries(t *testing.T) {
	ops := tid(t, "ops")
	p := state.Pending{ID: evID(1), Room: proto.PurposeMain, Item: records.KindNotice, SentMS: 1, From: agent(ops, 3)}
	notice := proto.Verdict{Carried: true, Content: proto.Content{
		Notice:  proto.Notice{Event: "left", Subject: agent(ops, 3), Reason: "bye"},
		Carried: proto.Carried{Kind: "ping", Verb: "review", From: "x", Text: "t"},
	}}
	r, ok := itemRecord(ops, p, notice, team.InQuestion{}, testNamer(ops), nil).(records.Notice)
	if !ok || r.Subject != "repo.3" || r.Carried == nil || *r.Carried.Verb != "review" {
		t.Fatalf("notice = %+v", r)
	}
}

func TestATimeoutRendersFromItsKeyAndTheOutbox(t *testing.T) {
	ops := tid(t, "ops")
	ref := "pr:2"
	p := state.Pending{ID: evID(7) + "~repo.3+site.podman", Item: records.KindTimeout}
	pings := []state.Ping{{ID: evID(6), Verb: "x"}, {ID: evID(7), Verb: "review", Ref: &ref}}
	if r, ok := itemRecord(ops, p, proto.Verdict{}, team.InQuestion{}, testNamer(ops), pings).(records.Timeout); !ok || r.Silent != "repo.3+site.podman" || r.Verb == nil || *r.Verb != "review" || r.Ref != &ref || r.Question != nil {
		t.Fatalf("timeout = %+v", r)
	}
	p.ID = evID(7)
	if r, ok := itemRecord(ops, p, proto.Verdict{}, team.InQuestion{}, testNamer(ops), pings).(records.Timeout); !ok || r.Silent != "" || r.Verb != nil || r.Question != nil {
		t.Fatalf("an unkeyed timeout = %+v", r)
	}
	p.ID = evID(9) + "~repo.3+site.podman"
	if r, ok := itemRecord(ops, p, proto.Verdict{}, team.InQuestion{}, testNamer(ops), pings).(records.Timeout); !ok || r.Silent != "repo.3+site.podman" || r.Verb != nil || r.Ref != nil {
		t.Fatalf("a timeout whose ping the outbox lacks = %+v", r)
	}
}

// agentShareFull is 1792 agent items of ops's coordinator, from n on: pending's agent share
// filled.
func agentShareFull(ops paths.TeamID, n int) []team.Item {
	batch := make([]team.Item, 0, 1792)
	for i := n; i < n+1792; i++ {
		it := humanItem(ops, i, int64(i), "")
		it.Pending.Item, it.Verdict.Content.Body = records.KindPeer, "x"
		it.Pending.From = agent(ops, 2)
		batch = append(batch, it)
	}
	return batch
}

// An answer whose item a full agent share bounces does not settle its ping: the ping stays open
// for its addressee, and no answered: line is owed for it.
func TestAnAnswerThatOverflowsLeavesItsPingOpen(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	p := outPing(1, startWall, agent(ops, 2))
	w.heldWith(ops, w.pingStore(ops, p))
	w.persistBatch(team.Batch{Team: ops, Items: agentShareFull(ops, 100)})
	done := ans(p, agent(ops, 2), 50, startWall+1000)
	it := peerItem(ops, 50, startWall+1000, "done")
	it.Pending.Item, it.Pending.NotBefore = records.KindPing, startWall+60_000
	w.persistBatch(team.Batch{Team: ops, NextBatch: "s2", Items: []team.Item{it}, Answered: []team.Answer{done}})
	s := w.store(ops)
	if !slices.ContainsFunc(s.Dropped, func(d state.Dropped) bool { return d.ID == evID(50) && d.Reason == proto.ReasonRate }) {
		t.Fatalf("the answer was not bounced rate: dropped %+v", s.Dropped)
	}
	if got := s.Outbox.Pings[0].Answered; len(got) != 0 {
		t.Fatalf("a bounced answer settled its ping: answered %v", got)
	}
}

// A full agent share does not stall the sync on an item that is not held: an agent's PEER is
// bounced rate, and an admin notice, which owes no bounce, is listed in the drop ledger (where
// `dropped --redeliver` reaches it) with no receipt; the batch is written and its position kept.
func TestAFullAgentShareDoesNotStallOnAnUnheldItem(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	w.persistBatch(team.Batch{Team: ops, Items: agentShareFull(ops, 100)})
	notice := peerItem(ops, 50, 50, "")
	notice.Pending.Item, notice.Pending.From = records.KindNotice, proto.AdminID(paths.ServerName(ops))
	peer := peerItem(ops, 51, 51, "unheld")
	_, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s2", Items: []team.Item{notice, peer}})
	check(t, err)
	s := w.store(ops)
	listed := func(id string) bool {
		return slices.ContainsFunc(s.Dropped, func(d state.Dropped) bool { return d.ID == id && d.Reason == proto.ReasonRate })
	}
	if s.Sync.NextBatch != "s2" || !listed(evID(50)) || !listed(evID(51)) {
		t.Fatalf("next batch %q, dropped %+v", s.Sync.NextBatch, s.Dropped)
	}
	wantOwed := []state.Owed{{Of: evID(51), To: agent(ops, 2), State: proto.ReceiptBounced, Reason: proto.ReasonRate, AtMS: startWall}}
	if !slices.Equal(s.Owed, wantOwed) {
		t.Fatalf("owed %+v", s.Owed)
	}
}

// Plan 00267 C4's bound: a held agent item that finds pending's agent share full bounces rate
// (listed in the drop ledger, a bounced receipt owed its sender) instead of refusing the batch;
// the rest of the batch is kept.
func TestAHeldItemPastTheAgentShareBouncesRate(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.held(ops)
	batch := make([]team.Item, 0, 1794)
	for i := 1; i <= 1792; i++ {
		it := humanItem(ops, i, int64(i), "")
		it.Pending.Item, it.Verdict.Content.Body = records.KindPeer, "x"
		it.Pending.From = agent(ops, 2)
		batch = append(batch, it)
	}
	held := batch[0]
	held.Pending.ID, held.Verdict.Event.ID, held.Pending.SentMS = evID(5000), evID(5000), 900
	held.Pending.NotBefore = startWall + 60_000
	batch = append(batch, held, humanItem(ops, 6000, 901, "a human still fits"))
	_, err := w.e.Persist(t.Context(), team.Batch{Team: ops, NextBatch: "s1", Items: batch})
	check(t, err)
	s := w.store(ops)
	if len(s.Pending) != 1793 || slices.ContainsFunc(s.Pending, func(p state.Pending) bool { return p.ID == evID(5000) }) {
		t.Fatalf("pending holds %d, the held item among them or the human missing", len(s.Pending))
	}
	wantDropped := []state.Dropped{{ID: evID(5000), Room: proto.PurposeMain, From: agent(ops, 2), SentMS: 900, AtMS: startWall, Reason: proto.ReasonRate}}
	wantOwed := []state.Owed{{Of: evID(5000), To: agent(ops, 2), State: proto.ReceiptBounced, Reason: proto.ReasonRate, AtMS: startWall}}
	if !slices.Equal(s.Dropped, wantDropped) || !slices.Equal(s.Owed, wantOwed) || s.Sync.NextBatch != "s1" {
		t.Fatalf("dropped %+v, owed %+v, next batch %q", s.Dropped, s.Owed, s.Sync.NextBatch)
	}
}
