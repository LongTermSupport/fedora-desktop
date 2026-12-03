package engine

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/leakcheck"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/faketranscript"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// heardSend has team a's store track this member's send n to agent 2, whose receipt in st was
// heard at startWall-5: one unfetched row.
func (pw *pworld) heardSend(a paths.TeamID, n int, st, reason string) {
	pw.t.Helper()
	pw.change(a, func(s *state.Store) {
		s.AddSent(evID(n), []string{agent(a, 2)}, startWall-10)
		if !s.Hear(state.Heard{Of: evID(n), From: agent(a, 2), State: st, Reason: reason, AtMS: startWall - 5}) {
			pw.t.Fatal("the receipt was not heard")
		}
	})
}

// sentRow is team a's row of send n to agent 2.
func (pw *pworld) sentRow(a paths.TeamID) state.Sent {
	pw.t.Helper()
	rows := pw.store(a).Sent
	if len(rows) != 1 {
		pw.t.Fatalf("the sent list: %+v", rows)
	}
	return rows[0]
}

func handleOf(t *testing.T, a paths.TeamID, n int) string {
	t.Helper()
	h, ok := proto.AgentHandle(agent(a, n), paths.ServerName(a))
	if !ok {
		t.Fatalf("agent %d has no handle", n)
	}
	return h.String()
}

// Plan 00267 Task 7.2: an unfetched receipt rides in the next delivery's STATUS section, the
// awaiting entry keeps its row's key, and the row is marked fetched at the delivery's proof.
func TestAnUnfetchedReceiptRidesAndIsFetchedAtTheProof(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	pw.heardSend(a, 50, proto.ReceiptBounced, proto.ReasonStale)
	text := pw.deliver(a, false, peerItem(a, 1, startWall, "status"))
	line := "\nreceipt: '" + evID(50) + "' to " + handleOf(t, a, 2) + ": bounced (stale)"
	if !strings.Contains(text, "STATUS, 1 receipt:") || !strings.Contains(text, line) {
		t.Fatalf("the delivery carries no status section:\n%s", text)
	}
	s := pw.store(a)
	if want := []state.SentKey{state.KeyOf(pw.sentRow(a))}; len(s.Awaiting) != 1 || !slices.Equal(s.Awaiting[0].Rows, want) {
		t.Fatalf("the awaiting entry's rows: %+v, want %+v", s.Awaiting, want)
	}
	if pw.sentRow(a).Fetched {
		t.Fatal("the row is fetched before the delivery is proven")
	}
	pw.tr.Record(text, faketranscript.Busy, 0)
	pw.settled(a)
	if !pw.sentRow(a).Fetched {
		t.Fatalf("the proven delivery's row is not fetched: %+v", pw.sentRow(a))
	}
}

// Plan 00267 Task 7.2: a delivery that is never proven (declared missing) leaves its rows
// unfetched; recv then prints them as receipt records beside its items, and they are fetched
// once its ack says they were printed.
func TestAnUnprovenDeliveryLeavesItsRowsForRecv(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	pw.heardSend(a, 50, proto.ReceiptHeld, proto.ReasonRate)
	text := pw.deliver(a, false, humanItem(a, 1, startWall, "one"), humanItem(a, 2, startWall+1, "two"))
	if !strings.Contains(text, "STATUS, 1 receipt:") {
		t.Fatalf("no status section:\n%s", text)
	}
	for range 3 {
		pw.quietFor(20*time.Minute - time.Second)
		pw.tr.Noise(1)
		pw.grown(pw.tr.Path())
	}
	pw.quietFor(3 * time.Second)
	checkMissing(t, pw.store(a), nonceOf(t, text))
	if pw.sentRow(a).Fetched {
		t.Fatal("a missing delivery's row is fetched")
	}
	d, out := pw.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
	if d.Exit != 0 || d.Ack == "" {
		t.Fatalf("recv = %+v", d)
	}
	var got []records.Receipt
	for _, r := range out.recs {
		if r, ok := r.(records.Receipt); ok {
			got = append(got, r)
		}
	}
	if len(got) != 1 || got[0].ID != evID(50) || got[0].To != handleOf(t, a, 2) || got[0].State != proto.ReceiptHeld ||
		got[0].Reason == nil || *got[0].Reason != proto.ReasonRate || got[0].Team != a {
		t.Fatalf("recv's receipt records: %+v", got)
	}
	if _, last := out.recs[len(out.recs)-1].(records.Receipt); !last {
		t.Errorf("the receipt does not follow the items: %+v", out.recs)
	}
	if pw.sentRow(a).Fetched {
		t.Fatal("the row is fetched before recv's ack")
	}
	check(t, pw.e.Ack(t.Context(), d.Ack))
	if !pw.sentRow(a).Fetched {
		t.Fatalf("the row recv printed is not fetched after its ack: %+v", pw.sentRow(a))
	}
}

// Plan 00267 Task 7.2: a receipt never makes a recv of its own, and rows a recv printed whose
// records were returned (no ack) stay unfetched.
func TestRecvPrintsReceiptsOnlyBesideItems(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	pw.heardSend(a, 50, proto.ReceiptDelivered, "")
	if d, out := pw.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{}); d.Exit != 0 || d.Ack != "" || len(out.recs) != 0 {
		t.Fatalf("recv with only a receipt: %+v, %+v", d, out.recs)
	}
	pw.persist(a, humanItem(a, 1, startWall, "one"))
	d, out := pw.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
	if d.Ack == "" || !slices.ContainsFunc(out.recs, func(r records.Record) bool { _, ok := r.(records.Receipt); return ok }) {
		t.Fatalf("recv beside an item: %+v, %+v", d, out.recs)
	}
	check(t, pw.e.Return(t.Context(), d.Ack))
	if pw.sentRow(a).Fetched {
		t.Fatal("a returned recv's row is fetched")
	}
}

// The awaiting entry's bound (fixed with Plan 00267 Task 7.2): a delivery whose items would
// make its awaiting entry larger than the store holds carries only what the entry holds, the
// rest pending; before, the entry's write was refused at every slot and nothing was delivered.
func TestADeliveryCarriesNoMoreThanItsAwaitingEntryHolds(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	items := make([]team.Item, 0, 400)
	for n := 1; n <= 400; n++ {
		notice := peerItem(a, n, startWall+int64(n), "")
		notice.Pending.Item = records.KindNotice
		notice.Verdict.Content = proto.Content{Notice: proto.Notice{Event: proto.EventLeft, Subject: agent(a, 2), Reason: "exit"}}
		items = append(items, notice)
	}
	dw.persist(a, items...)
	dw.facts(false)
	refused := "its awaiting entry was not persisted"
	leakcheck.Poll(t, func() bool { return dw.dial.writeCount() > 0 || strings.Contains(dw.log.String(), refused) })
	if n := dw.dial.writeCount(); n != 1 || strings.Contains(dw.log.String(), refused) {
		t.Fatalf("%d user lines written, want the one delivery; the log:\n%s", n, dw.log.String())
	}
	if ev := dw.next(); !strings.Contains(ev.text, "more pending") {
		t.Fatalf("the first delivery: %q", ev.text)
	}
	s := dw.store(a)
	if len(s.Awaiting) != 1 {
		t.Fatalf("the awaiting entries: %d", len(s.Awaiting))
	}
	if err := s.Awaiting[0].Fits(); err != nil {
		t.Fatalf("the awaiting entry: %v", err)
	}
}

// Plan 00267 Task 7.2, the rows' share of the same bound: more unfetched receipts than an
// awaiting entry holds keys for ride only as far as it holds them; the rest stay unfetched
// for a later delivery, and the delivery is written.
func TestADeliveryCarriesNoMoreRowsThanItsAwaitingEntryHolds(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	pw.change(a, func(s *state.Store) {
		for n := 100; n < 300; n++ {
			s.AddSent(evID(n), []string{agent(a, 2)}, startWall-10)
			s.Hear(state.Heard{Of: evID(n), From: agent(a, 2), State: proto.ReceiptDelivered, AtMS: startWall - 5})
		}
	})
	pw.persist(a, peerItem(a, 1, startWall, "status"))
	pw.facts(false)
	refused := "its awaiting entry was not persisted"
	leakcheck.Poll(t, func() bool { return pw.dial.writeCount() > 0 || strings.Contains(pw.log.String(), refused) })
	if n := pw.dial.writeCount(); n != 1 || strings.Contains(pw.log.String(), refused) {
		t.Fatalf("%d user lines written, want the one delivery; the log:\n%s", n, pw.log.String())
	}
	ev := pw.next()
	s := pw.store(a)
	if len(s.Awaiting) != 1 || len(s.Awaiting[0].Rows) == 0 || len(s.Awaiting[0].Rows) >= 200 {
		t.Fatalf("the awaiting entries: %+v", s.Awaiting)
	}
	if err := s.Awaiting[0].Fits(); err != nil {
		t.Fatalf("the awaiting entry: %v", err)
	}
	if !strings.Contains(ev.text, "STATUS, "+strconv.Itoa(len(s.Awaiting[0].Rows))+" receipts:") {
		t.Fatalf("the status section does not hold the rows kept:\n%s", ev.text)
	}
}

// The missed entry's share of the bound: a delivery declared missing moves its items to a
// missed entry, so a delivery carries no more items than that entry holds either; before, a
// wide delivery's missing declaration was refused at every round and never settled.
func TestAWideDeliveryCanBeDeclaredMissing(t *testing.T) {
	pw := newProofWorld(t)
	a := tid(t, "alpha")
	pw.live(a)
	items := make([]team.Item, 0, 60)
	for n := 1; n <= 60; n++ {
		items = append(items, peerItem(a, n, startWall+int64(n), "n"))
	}
	text := pw.deliver(a, false, items...)
	for range 3 {
		pw.quietFor(20*time.Minute - time.Second)
		pw.tr.Noise(1)
		pw.grown(pw.tr.Path())
	}
	pw.quietFor(3 * time.Second)
	s := pw.store(a)
	missed := slices.IndexFunc(s.Missed, func(m state.Missed) bool { return m.Nonce == nonceOf(t, text) })
	if missed < 0 || len(s.Missed[missed].IDs) <= 13 || strings.Contains(pw.log.String(), "the proof's write failed") {
		t.Fatalf("after the hour: missed %+v; the log:\n%s", s.Missed, pw.log.String())
	}
}
