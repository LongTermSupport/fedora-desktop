package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// sentStatus is the sent-status op's answer.
func (w *world) sentStatus(a wire.SentArgs) answer {
	w.t.Helper()
	return w.request(w.t.Context(), wire.OpSentStatus, a, nil)
}

// receiptsOf are an answer's receipt records.
func receiptsOf(a answer) []records.Receipt {
	var out []records.Receipt
	for _, r := range a.out.recs {
		if rc, ok := r.(records.Receipt); ok {
			out = append(out, rc)
		}
	}
	return out
}

// Plan 00267 C5, C7: status <id> reads the reports room from the send on, and shows each
// addressee's latest receipt with its kit; an addressee with no receipt on an older kit is "accepted,
// cannot confirm". The rows shown are marked fetched, in one store write.
func TestStatusOfASendShowsEachAddresseesReceipt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2", "alice"))
	s := w.store(ops)
	at := s.SentOf(id)[0].AtMS
	f.mu.Lock()
	f.receipts = []state.Heard{{Of: id, From: agent(ops, 2), State: proto.ReceiptBounced, Reason: proto.ReasonStale, AtMS: at + 5}}
	f.kits = map[string]int64{agent(ops, 2): 4, agent(ops, 3): 0}
	f.mu.Unlock()
	a := w.sentStatus(wire.SentArgs{ID: &id})
	if a.d.Error != nil {
		t.Fatalf("status <id> = %v", a.d.Error)
	}
	got := receiptsOf(a)
	if len(got) != 2 {
		t.Fatalf("receipts %+v, want two", got)
	}
	r2, r3 := got[0], got[1]
	if r2.Team != ops || r2.ID != id || r2.To != "repo.2+site.podman" || r2.SentMS != at || r2.State != proto.ReceiptBounced ||
		r2.Reason == nil || *r2.Reason != proto.ReasonStale || r2.AtMS == nil || *r2.AtMS != at+5 || r2.Kit == nil || *r2.Kit != 4 || !r2.Confirmable {
		t.Errorf("repo.2's receipt %+v", r2)
	}
	if r3.To != "repo.3+site.podman" || r3.State != records.ReceiptNone || r3.Reason != nil || r3.AtMS != nil ||
		r3.Kit == nil || *r3.Kit != 0 || r3.Confirmable {
		t.Errorf("the coordinator's receipt %+v, want none on an older kit, not confirmable", r3)
	}
	f.mu.Lock()
	since := f.readSince
	f.mu.Unlock()
	if len(since) == 0 || since[len(since)-1] != at {
		t.Errorf("the reports room was read from %v, want the send's time %d", since, at)
	}
	s = w.store(ops)
	rows := s.SentOf(id)
	if !rows[0].Fetched || rows[0].State != proto.ReceiptBounced || rows[1].Fetched {
		t.Errorf("rows after status %+v: the heard row fetched, the one with no receipt not", rows)
	}
}

// An addressee not seen since the link started has a null kit, and is still confirmable.
func TestAnAddresseeNotSeenHasANullKit(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	got := receiptsOf(w.sentStatus(wire.SentArgs{ID: &id}))
	if len(got) != 1 || got[0].Kit != nil || !got[0].Confirmable || got[0].State != records.ReceiptNone {
		t.Fatalf("receipts %+v, want one with no receipt, kit null, confirmable", got)
	}
}

// An id this member's sent list does not hold is not-found, naming how to find a send.
func TestStatusOfAnIDNotSentIsNotFound(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	other := evID(77)
	a := w.sentStatus(wire.SentArgs{Team: &ops, ID: &other})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotFound {
		t.Fatalf("status of an unknown id = %+v", a.d)
	}
}

// --all-open shows every row of each send still open, and none of a send every addressee closed.
func TestAllOpenShowsTheOpenSends(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	done := posted(t, w.say(&ops, "first", "repo.2"))
	open := posted(t, w.say(&ops, "second", "repo.2"))
	s := w.store(ops)
	at := s.SentOf(done)[0].AtMS
	f.mu.Lock()
	f.receipts = []state.Heard{{Of: done, From: agent(ops, 2), State: proto.ReceiptDelivered, AtMS: at + 1}}
	f.mu.Unlock()
	check(t, w.e.Heard(t.Context(), ops, f.receipts))
	got := receiptsOf(w.sentStatus(wire.SentArgs{AllOpen: true}))
	if len(got) != 1 || got[0].ID != open || got[0].State != records.ReceiptNone {
		t.Fatalf("--all-open %+v, want the open send alone", got)
	}
}

// A meta room not joined yet is not-ready: no receipt can be read, and the refusal names the
// next step. The reports room has no say in it: receipts are not posted there.
func TestStatusOfASendWithNoMetaRoomIsNotReady(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	f.mu.Lock()
	f.meta = team.ReportsRoom{State: team.ReportsJoining}
	f.mu.Unlock()
	a := w.sentStatus(wire.SentArgs{ID: &id})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotReady || !strings.Contains(a.d.Error.Message, "meta room") {
		t.Fatalf("status with the meta room not joined = %+v", a.d)
	}
}

// A failed read of the reports room is the team's error; nothing is marked fetched.
func TestAFailedReceiptReadIsTheTeamsError(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	f.mu.Lock()
	f.readErr = exits.New(exits.CodeUnreachable, &ops, "team {} did not answer; run status", exits.Team(ops))
	f.mu.Unlock()
	a := w.sentStatus(wire.SentArgs{ID: &id})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeUnreachable {
		t.Fatalf("status with a failed read = %+v", a.d)
	}
	s := w.store(ops)
	if rows := s.SentOf(id); rows[0].Fetched {
		t.Errorf("a failed read marked %+v fetched", rows[0])
	}
}

// Plan 00267 C7, Task 5.3: status's member records carry each member's kit as last seen: null
// for one not seen since the link started, 0 for an older kit.
func TestStatusShowsEachMembersKit(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	f.mu.Lock()
	f.kits = map[string]int64{agent(ops, 2): 0, agent(ops, 3): 5}
	f.mu.Unlock()
	kits := map[string]*int64{}
	for _, r := range w.statusRecords(&ops) {
		if m, ok := r.(records.Member); ok {
			kits[m.Handle] = m.Kit
		}
	}
	if k := kits["repo.2+site.podman"]; k == nil || *k != 0 {
		t.Errorf("repo.2's kit %v, want 0", k)
	}
	if k := kits["repo.3+site.podman"]; k == nil || *k != 5 {
		t.Errorf("repo.3's kit %v, want 5", k)
	}
	if k, listed := kits["repo.1+site.podman"]; !listed || k != nil {
		t.Errorf("repo.1's kit %v (listed %t), want null", k, listed)
	}
}
