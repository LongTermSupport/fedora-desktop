package teamsync

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/leakcheck"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// postReceipt posts local's teamchat.receipt r in the reports room, local joining it first.
func (w *world) postReceipt(local string, r proto.Receipt) string {
	w.t.Helper()
	c := w.client(local)
	_, err := c.Join(w.t.Context(), w.ids.Reports)
	check(w.t, err)
	content, err := proto.ReceiptContent(r)
	check(w.t, err)
	id, err := c.Send(w.t.Context(), w.ids.Reports, proto.MessageType, "", content.Compact())
	check(w.t, err)
	return id
}

// Plan 00267 C5: the receipts to this member are read from the reports room, each with the
// addressee that posted it; one to another member, one from outside the roster and a report are
// not this member's, and one older than the bound asked for is not read back.
func TestReadReceiptsFindsTheReceiptsToThisMember(t *testing.T) {
	w := newWorld(t)
	tm, waits := w.owedTeam(newFakeReceipts())
	waitReportsJoined(t, tm)
	of := w.agentText(me, "hello", user(peer))
	w.clk.Advance(time.Second)
	mine := proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, At: w.clk.WallMS()}
	w.postReceipt(peer, mine)
	w.postReceipt(coord, proto.Receipt{Of: of, To: []string{user(peer)}, State: proto.ReceiptDelivered, At: w.clk.WallMS()})
	got, err := tm.ReadReceipts(t.Context(), 0)
	check(t, err)
	want := []state.Heard{{Of: of, From: user(peer), State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, AtMS: mine.At}}
	if !slices.Equal(got, want) {
		t.Fatalf("ReadReceipts = %+v, want %+v", got, want)
	}
	if kits := tm.Kits(); kits[user(peer)] != proto.KitLevel {
		t.Errorf("Kits = %v, want the peer at kit %d from its receipt", kits, proto.KitLevel)
	}
	if got, err := tm.ReadReceipts(t.Context(), w.clk.WallMS()+1); err != nil || len(got) != 0 {
		t.Errorf("ReadReceipts after every receipt = %+v, %v; want none", got, err)
	}
	if n := len(waits); n != 0 {
		t.Errorf("the receipt senders, owing nothing, waited %d backoffs", n)
	}
}

// emptyPageFirst makes the next read of room's /messages an empty page with an end token from
// which a backward read holds every event (project_empty_page_end): the events the server
// dropped from a page, with more beyond them.
func (w *world) emptyPageFirst(room string) {
	body := []byte(`{"chunk":[],"start":"999999","end":"999999"}`)
	path := strings.TrimPrefix(room, "!") + "/messages"
	w.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: path, Status: http.StatusOK, Body: body})
}

// An empty page with an end token is read past: the receipt beyond it is found.
func TestReadReceiptsReadsPastAnEmptyPage(t *testing.T) {
	w := newWorld(t)
	tm, waits := w.owedTeam(newFakeReceipts())
	waitReportsJoined(t, tm)
	of := w.agentText(me, "hello", user(peer))
	w.clk.Advance(time.Second)
	mine := proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, At: w.clk.WallMS()}
	w.postReceipt(peer, mine)
	w.emptyPageFirst(w.ids.Reports)
	got, err := tm.ReadReceipts(t.Context(), 0)
	check(t, err)
	want := []state.Heard{{Of: of, From: user(peer), State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, AtMS: mine.At}}
	if !slices.Equal(got, want) {
		t.Fatalf("ReadReceipts past an empty page = %+v, want %+v", got, want)
	}
	if n := len(waits); n != 0 {
		t.Errorf("the receipt senders, owing nothing, waited %d backoffs", n)
	}
}

// fillReports posts n receipts from local to another member into the reports room: traffic
// that is no receipt to this member.
func (w *world) fillReports(local, of string, n int) {
	w.t.Helper()
	c := w.client(local)
	_, err := c.Join(w.t.Context(), w.ids.Reports)
	check(w.t, err)
	content, err := proto.ReceiptContent(proto.Receipt{Of: of, To: []string{user(peer)}, State: proto.ReceiptDelivered, At: w.clk.WallMS()})
	check(w.t, err)
	for range n {
		_, err := c.Send(w.t.Context(), w.ids.Reports, proto.MessageType, "", content.Compact())
		check(w.t, err)
	}
}

// readUntil reads the receipts at most tries times, each read one tick of the loop, until they
// hold want; every read must succeed, none may refuse.
func readUntil(t *testing.T, tm *Team, sinceMS int64, tries int, want state.Heard) {
	t.Helper()
	var all []state.Heard
	for range tries {
		got, next, err := tm.readReceiptsOn(t.Context(), sinceMS)
		if err != nil {
			t.Fatalf("readReceiptsOn = %v, want each tick to read on", err)
		}
		tm.keepHeard(next)
		all = append(all, got...)
		if slices.Contains(all, want) {
			return
		}
	}
	t.Fatalf("after %d reads the receipts read are %+v, want %+v among them", tries, all, want)
}

// reads counts fakehs's /messages reads of room.
func (w *world) reads(room string) int {
	n := 0
	for _, r := range w.srv.Requests() {
		if r.Method == http.MethodGet && strings.Contains(r.Path, strings.TrimPrefix(room, "!")+"/messages") {
			n++
		}
	}
	return n
}

// Plan 00267 Task 8.1 (the page-cap review, cap 3): an open send whose receipt has 1,100 other
// events after it, past one tick's 1,000, is not refused: the backward read goes on from where
// it stopped at the next tick and finds the receipt; and a receipt posted later, with 1,100
// events after it again, is read forward from the position kept, never by a re-read from the
// live end.
func TestReadReceiptsReadsOnPastOneTicksPages(t *testing.T) {
	w := newWorld(t)
	tm, waits := w.owedTeam(newFakeReceipts())
	waitReportsJoined(t, tm)
	since := w.clk.WallMS()
	of := w.agentText(me, "hello", user(peer))
	w.clk.Advance(time.Second)
	held := proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, At: w.clk.WallMS()}
	w.postReceipt(peer, held)
	w.fillReports(coord, of, 1100)
	readUntil(t, tm, since, 2, state.Heard{Of: of, From: user(peer), State: held.State, Reason: held.Reason, AtMS: held.At})
	w.clk.Advance(time.Second)
	done := proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptDelivered, At: w.clk.WallMS()}
	w.postReceipt(peer, done)
	w.fillReports(coord, of, 1100)
	before := w.reads(w.ids.Reports)
	readUntil(t, tm, since, 2, state.Heard{Of: of, From: user(peer), State: done.State, AtMS: done.At})
	if n := w.reads(w.ids.Reports) - before; n > 2*maxHeardPages {
		t.Errorf("the later receipt took %d page reads, want at most %d: the position was not kept", n, 2*maxHeardPages)
	}
	if n := len(waits); n != 0 {
		t.Errorf("the receipt senders, owing nothing, waited %d backoffs", n)
	}
}

// A tick's receipts whose hand-over failed are read again at the next tick: the position moves
// only once the engine took them (review of Task 8.1, finding 1).
func TestReceiptsNotTakenAreReadAgainAtTheNextTick(t *testing.T) {
	w := newWorld(t)
	tm, waits := w.owedTeam(newFakeReceipts())
	waitReportsJoined(t, tm)
	since := w.clk.WallMS()
	of := w.agentText(me, "hello", user(peer))
	w.clk.Advance(time.Second)
	held := proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonAbsent, At: w.clk.WallMS()}
	w.postReceipt(peer, held)
	want := state.Heard{Of: of, From: user(peer), State: held.State, Reason: held.Reason, AtMS: held.At}
	for tick := range 2 {
		got, next, err := tm.readReceiptsOn(t.Context(), since)
		if err != nil || !slices.Contains(got, want) || !next.begun {
			t.Fatalf("tick %d, the previous one not kept, read %+v, %v; want the receipt", tick, got, err)
		}
	}
	if n := len(waits); n != 0 {
		t.Errorf("the receipt senders, owing nothing, waited %d backoffs", n)
	}
}

// The `sent` verb's one read of the receipts since a time refuses past its page cap, naming the
// cap and the admin read, rather than answering a part (R94; review of Task 8.1, finding 3).
func TestReadReceiptsRefusesAtItsPageCap(t *testing.T) {
	w := newWorld(t)
	tm, waits := w.owedTeam(newFakeReceipts())
	waitReportsJoined(t, tm)
	since := w.clk.WallMS()
	of := w.agentText(me, "hello", user(peer))
	w.fillReports(coord, of, maxHeardPages*heardPage+10)
	got, err := tm.ReadReceipts(t.Context(), since)
	refusal, ok := errors.AsType[*exits.Error](err)
	if !ok || refusal.Code != exits.CodeUsage {
		t.Fatalf("ReadReceipts past its page cap = %+v, %v; want a usage refusal", got, err)
	}
	if !strings.Contains(err.Error(), "ask a human for an admin read") || len(waits) != 0 {
		t.Errorf("the refusal %q does not name the admin read, or the senders waited %d backoffs", err, len(waits))
	}
}

// heardReceipts is a fakeReceipts that also takes the receipts the team read for this member.
type heardReceipts struct {
	*fakeReceipts

	mu    sync.Mutex
	open  bool
	heard []state.Heard
}

func (h *heardReceipts) OpenSent(paths.TeamID) (int64, bool, <-chan struct{}) {
	h.fakeReceipts.mu.Lock()
	defer h.fakeReceipts.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	return 0, h.open, h.changed
}

func (h *heardReceipts) Heard(_ context.Context, _ paths.TeamID, hs []state.Heard) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.heard = append(h.heard, hs...)
	return nil
}

func (h *heardReceipts) got() []state.Heard {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.heard)
}

// Plan 00267 C5, Task 7.2: while a send of this member's is open its receipts are read on the
// team's clock, every heardEvery, and handed to the engine; with none open nothing is read.
func TestTheReceiptsOfAnOpenSendAreReadOnTheClock(t *testing.T) {
	w := newWorld(t)
	rc := &heardReceipts{fakeReceipts: newFakeReceipts()}
	tm := w.newTeam(withReceipts(rc))
	r := w.startTeam(tm)
	w.batch()
	r.poll(w.t)
	waitReportsJoined(t, tm)
	of := w.agentText(me, "hello", user(peer))
	w.postReceipt(peer, proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptDelivered, At: w.clk.WallMS()})
	rc.change()
	if n := len(rc.got()); n != 0 {
		t.Fatalf("with no send open, %d receipts were read", n)
	}
	rc.mu.Lock()
	rc.open = true
	rc.mu.Unlock()
	rc.change()
	leakcheck.Poll(t, func() bool { return len(rc.got()) >= 1 })
	if got := rc.got()[0]; got.Of != of || got.From != user(peer) || got.State != proto.ReceiptDelivered {
		t.Fatalf("heard %+v", got)
	}
	w.postReceipt(peer, proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptRecorded, At: w.clk.WallMS() + 1})
	rc.change()
	leakcheck.Poll(t, func() bool {
		return slices.ContainsFunc(rc.got(), func(h state.Heard) bool { return h.State == proto.ReceiptRecorded })
	})
}

// change closes the receipt lists' channel, as a change of the engine's lists does.
func (h *heardReceipts) change() {
	h.fakeReceipts.mu.Lock()
	defer h.fakeReceipts.mu.Unlock()
	h.changeLocked()
}
