package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// forgePing is the first event, agent 2's done ping to this seat (agent 1) with a reference, as a
// batch carries it: held for a forge recheck (Plan 00267 Task 3.2) until at, why "" for none.
func forgePing(t *testing.T, ops paths.TeamID, why string, at int64) team.Item {
	t.Helper()
	content, err := proto.Parse([]byte(`{"msgtype":"m.notice","body":"done","teamchat.ping":{"v":1,"kit":1,"verb":"done","to":["` +
		agent(ops, 1) + `"],"ref":"commit:example-org/repo@0000000000000000000000000000000000000001"}}`))
	check(t, err)
	verb := proto.VerbDone
	return team.Item{
		Pending: state.Pending{
			ID: evID(1), Room: proto.PurposeMain, Item: records.KindPing, SentMS: startWall, From: agent(ops, 2),
			Verb: &verb, NotBefore: at, HeldWhy: why,
		},
		Verdict: proto.Verdict{
			Outcome: proto.Deliver, Kind: proto.KindPing, Class: proto.SenderCoordinator,
			Event:   proto.Event{ID: evID(1), Sender: agent(ops, 2), OriginTs: startWall, Content: content},
			Content: proto.Content{Key: proto.KeyPing, Ping: proto.Ping{Verb: verb, To: []string{agent(ops, 1)}}},
		},
	}
}

// A forge-held item is never shown before it is rechecked: before its time the delivery loop
// waits for it; at its time it is re-fetched (its check asked again) even when its content is
// in memory.
func TestAForgeHeldItemIsRecheckedAtItsTime(t *testing.T) {
	ops := tid(t, "ops")
	it := forgePing(t, ops, proto.ReasonUnresolved, 5_000)
	h := &held{id: ops, store: &state.Store{Pending: []state.Pending{it.Pending}}, content: map[string]proto.Verdict{evID(1): it.Verdict}}
	now := 10 * time.Second
	before, due := lookAt(h, now, 4_000)
	if len(before.items) != 0 || due != now+time.Second {
		t.Fatalf("before its time: items %v, due %s", before.items, due)
	}
	at, due := lookAt(h, now, 5_000)
	if len(at.items) != 1 || at.known[evID(1)] || due != 0 {
		t.Fatalf("at its time: items %v, known %v, due %s; want it, to be re-fetched", at.items, at.known, due)
	}
	if cands := at.plan().cands; len(cands) != 1 || !cands[0].fetch {
		t.Fatalf("plan %+v; want the item re-fetched", cands)
	}
}

// forgeWorld is a world whose team ops holds one forge-held ping, its roster verified, the
// recheck answering v.
func forgeWorld(t *testing.T, at int64, v proto.Verdict) (*world, *fakeTeam) {
	t.Helper()
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Pending = []state.Pending{forgePing(t, ops, proto.ReasonUnresolved, at).Pending}
	f := w.add(ops, encodeStore(t, s))
	f.notices.set(roster(ops))
	f.setVerdict(evID(1), v)
	return w, f
}

// recvOnce is one recv's record kinds, and the ids the team re-fetched.
type recvSeen struct {
	kinds   string
	fetched []string
}

func recvOnce(t *testing.T, w *world, f *fakeTeam) recvSeen {
	t.Helper()
	d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
	if d.Error != nil {
		t.Fatalf("recv refused: %+v", d.Error)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return recvSeen{kinds: out.kinds(), fetched: append([]string(nil), f.refetched...)}
}

func TestARecvNeverShowsAForgeHeldItemBeforeItsTime(t *testing.T) {
	w, f := forgeWorld(t, startWall+60_000, forgePing(t, tid(t, "ops"), "", 0).Verdict)
	if got := recvOnce(t, w, f); strings.Contains(got.kinds, "ping") || len(got.fetched) != 0 {
		t.Fatalf("recv = %s, re-fetched %v; want nothing shown or asked", got.kinds, got.fetched)
	}
}

func TestAProvenRecheckClearsTheHold(t *testing.T) {
	ops := tid(t, "ops")
	w, f := forgeWorld(t, startWall, forgePing(t, ops, "", 0).Verdict)
	if got := recvOnce(t, w, f); !strings.Contains(got.kinds, "ping") || len(got.fetched) != 1 {
		t.Fatalf("recv = %s, re-fetched %v; want the ping, rechecked", got.kinds, got.fetched)
	}
	if p := w.store(ops).Pending; len(p) != 1 || p[0].HeldWhy != "" || p[0].NotBefore != 0 {
		t.Fatalf("pending %+v; want the hold cleared", p)
	}
}

func TestATransientRecheckHoldsAgain(t *testing.T) {
	ops := tid(t, "ops")
	again := forgePing(t, ops, "", 0).Verdict
	again.NotBefore, again.HeldWhy = startWall+120_000, proto.ReasonForgeRate
	w, f := forgeWorld(t, startWall, again)
	if got := recvOnce(t, w, f); strings.Contains(got.kinds, "ping") {
		t.Fatalf("recv = %s; a held item was shown", got.kinds)
	}
	if p := w.store(ops).Pending; len(p) != 1 || p[0].HeldWhy != proto.ReasonForgeRate || p[0].NotBefore != startWall+120_000 {
		t.Fatalf("pending %+v; want it held again", p)
	}
	if !strings.Contains(w.log.String(), "held "+evID(1)+" again for a forge recheck (forge-rate)") {
		t.Fatalf("link.log = %q", w.log.String())
	}
}

// A recheck that disproves the item, or whose deadline passed, drops it into the ledger with
// its reason and bounces its sender, as a sync's drop does (C2). An answer gone stale while held
// (judged Record, which settles silently) is dropped `stale` the same way, never lost unseen.
func TestAFailedRecheckDropsAndBounces(t *testing.T) {
	for reason, outcome := range map[string]proto.Outcome{
		proto.ReasonProvenance: proto.Drop, proto.ReasonUnresolved: proto.Drop, proto.ReasonStale: proto.Record,
	} {
		t.Run(reason, func(t *testing.T) {
			ops := tid(t, "ops")
			dropped := forgePing(t, ops, "", 0).Verdict
			dropped.Outcome = outcome
			if outcome == proto.Drop {
				dropped.Reason = reason
			}
			w, f := forgeWorld(t, startWall, dropped)
			if got := recvOnce(t, w, f); strings.Contains(got.kinds, "ping") {
				t.Fatalf("recv = %s; a dropped item was shown", got.kinds)
			}
			droppedAndBounced(t, w, ops, reason)
		})
	}
}

// droppedAndBounced holds that ops's store dropped its one item for reason, in the ledger with
// its bounce to agent 2 queued, and said so in link.log.
func droppedAndBounced(t *testing.T, w *world, ops paths.TeamID, reason string) {
	t.Helper()
	s := w.store(ops)
	if len(s.Pending) != 0 {
		t.Fatalf("pending %+v", s.Pending)
	}
	if len(s.Drops) != 1 || s.Drops[0].ID != evID(1) || s.Drops[0].Reason != reason || s.Drops[0].Bounce != state.BounceOwed {
		t.Fatalf("drops %+v", s.Drops)
	}
	if len(s.Outgoing) != 1 || s.Outgoing[0].Of != evID(1) || s.Outgoing[0].Reason != reason || s.Outgoing[0].To[0] != agent(ops, 2) {
		t.Fatalf("outgoing %+v", s.Outgoing)
	}
	if !strings.Contains(w.log.String(), "dropped "+evID(1)+" at its forge recheck: "+reason) {
		t.Fatalf("link.log = %q", w.log.String())
	}
}

// A delivery shows only what is due: an item a limit holds waits for its time, and a forge-held
// item waits for its recheck, even when another item of the team goes now (Plan 00267 C3, Task
// 3.2).
func TestADeliveryLeavesTheItemsStillHeld(t *testing.T) {
	ops := tid(t, "ops")
	rate := agentItem(ops, 2, false).Pending
	rate.NotBefore, rate.HeldWhy = 9_000, proto.ReasonRate
	due := agentItem(ops, 3, false).Pending
	due.NotBefore, due.HeldWhy = 5_000, proto.ReasonBudget
	forge := forgePing(t, ops, proto.ReasonUnresolved, 5_000)
	h := &held{id: ops, store: &state.Store{Pending: []state.Pending{forge.Pending, rate, due}}, content: map[string]proto.Verdict{evID(1): forge.Verdict}}
	got := deliveryItems(h, 5_000)
	if len(got) != 1 || got[0].Pending.ID != evID(3) {
		t.Fatalf("delivered %+v; want only the item due", got)
	}
}

// The delivery loop's own recheck (prepare, with the team's roster): a forge-held item that
// falls due is re-fetched and, proven, delivered with its hold cleared.
func TestTheDeliveryLoopRechecksAForgeHeldItem(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	s := dw.newStore(a)
	s.Pending = []state.Pending{forgePing(t, a, proto.ReasonUnresolved, startWall).Pending}
	f := dw.add(a, encodeStore(t, s))
	<-f.running
	f.setVerdict(evID(1), forgePing(t, a, "", 0).Verdict)
	f.notices.set(roster(a))
	dw.facts(false)
	if ev := dw.next(); !strings.Contains(ev.text, evID(1)) {
		t.Fatalf("the rechecked item's delivery: %q", ev.text)
	}
	if p := dw.store(a).Pending; len(p) != 1 || p[0].ForgeHeld() || p[0].NotBefore != 0 {
		t.Fatalf("pending %+v; want the hold cleared", p)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.refetched) != 1 {
		t.Fatalf("re-fetched %v; want the one recheck", f.refetched)
	}
}
