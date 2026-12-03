package teamsync

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// joinReports joins each local to the reports room.
func (w *world) joinReports(locals ...string) {
	w.t.Helper()
	for _, local := range locals {
		if _, err := w.client(local).Join(w.t.Context(), w.roster.Rooms.Reports); err != nil {
			w.t.Fatalf("%s joins reports: %v", local, err)
		}
	}
}

// receipt posts from's receipt r in the reports room.
func (w *world) receipt(from string, r proto.Receipt) {
	w.t.Helper()
	content, err := proto.ReceiptContent(r)
	check(w.t, err)
	_, err = w.client(from).Send(w.t.Context(), w.roster.Rooms.Reports, proto.MessageType, "", content.Compact())
	check(w.t, err)
}

// statesByTo is a send's records by addressee handle.
func statesByTo(ss []records.SendState, id string) map[string]records.SendState {
	out := map[string]records.SendState{}
	for _, s := range ss {
		if s.ID == id {
			out[s.To] = s
		}
	}
	return out
}

// Plan 00267 Task 5.1 (C5): status <id> gives each addressee of an own send its latest receipt
// to this member, by `at`; awaiting for one seen with a kit that sends receipts and none yet;
// unconfirmable for one never seen with such a kit. A receipt to another member is not this
// send's.
func TestSendStatesOfOneSend(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	w.joinReports(me, coord, peer)
	id := w.agentText(me, "to three", user(coord), user(peer), user(deaf))
	w.receipt(coord, proto.Receipt{Of: id, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonRate, At: startMS + 1})
	w.receipt(coord, proto.Receipt{Of: id, To: []string{user(me)}, State: proto.ReceiptDelivered, At: startMS + 3})
	w.receipt(peer, proto.Receipt{Of: id, To: []string{user(me)}, State: proto.ReceiptDelivered, At: startMS + 5})
	// Older by `at` though posted later: the latest receipt is the one with the latest `at`.
	w.receipt(peer, proto.Receipt{Of: id, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonRate, At: startMS + 4})
	w.receipt(peer, proto.Receipt{Of: id, To: []string{user(coord)}, State: proto.ReceiptBounced, Reason: proto.ReasonVersion, At: startMS + 9})
	got, err := tm.SendStates(t.Context(), &id)
	check(t, err)
	by := statesByTo(got, id)
	if len(got) != 3 || len(by) != 3 {
		t.Fatalf("states %+v, want one each for coord, peer and deaf", got)
	}
	for _, s := range got {
		if s.Team != alphaID || s.SentMS <= 0 {
			t.Errorf("state %+v: team or sent time", s)
		}
	}
	if s := by[peer]; s.State != records.SendDelivered || s.AtMS == nil || *s.AtMS != startMS+5 || s.Reason != nil || s.Kit == nil || *s.Kit != proto.KitLevel {
		t.Errorf("peer %+v, want delivered at +5 with its kit", s)
	}
	if s := by[coord]; s.State != records.SendDelivered || s.AtMS == nil || *s.AtMS != startMS+3 || s.Kit == nil {
		t.Errorf("coord %+v, want delivered at +3", s)
	}
	if s := by[deaf]; s.State != records.SendUnconfirmable || s.AtMS != nil || s.Reason != nil || s.Kit != nil {
		t.Errorf("deaf %+v, want unconfirmable with no kit", s)
	}
}

// Plan 00267 Task 5.1 with 5.3: an addressee the link has judged with a kit that sends receipts,
// but with no receipt in the reports room's page, is awaiting with that kit, as its member record
// shows it; one never heard with a kit stays unconfirmable.
func TestSendStatesTakeTheKitsJudged(t *testing.T) {
	w := newWorld(t)
	r := w.start()
	w.joinReports(me)
	w.batch()
	r.poll(t)
	id := w.agentText(me, "to two", user(peer), user(deaf))
	w.agentText(peer, "hello", user(me))
	w.batch()
	r.poll(t)
	got, err := r.tm.SendStates(t.Context(), &id)
	check(t, err)
	by := statesByTo(got, id)
	if s := by[peer]; s.State != records.SendAwaiting || s.Kit == nil || *s.Kit != proto.KitLevel {
		t.Errorf("peer %+v, want awaiting with the kit judged", s)
	}
	if s := by[deaf]; s.State != records.SendUnconfirmable || s.Kit != nil {
		t.Errorf("deaf %+v, want unconfirmable with no kit", s)
	}
}

// Plan 00267 Task 5.1: --all-open gives the own sends with an addressee not yet delivered,
// bounced or recorded, oldest first; a held one stays open, with its reason.
func TestSendStatesAllOpen(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	w.joinReports(me, coord, peer)
	done := w.agentText(me, "done", user(coord), user(peer))
	held := w.agentText(me, "held", user(coord), user(peer))
	w.agentText(peer, "not mine", user(me))
	waiting := w.agentText(me, "waiting", user(coord), user(peer))
	for _, of := range []string{done, held, waiting} {
		w.receipt(coord, proto.Receipt{Of: of, To: []string{user(me)}, State: proto.ReceiptRecorded, At: startMS + 1})
	}
	w.receipt(peer, proto.Receipt{Of: done, To: []string{user(me)}, State: proto.ReceiptBounced, Reason: proto.ReasonVersion, At: startMS + 2})
	w.receipt(peer, proto.Receipt{Of: held, To: []string{user(me)}, State: proto.ReceiptHeld, Reason: proto.ReasonRate, At: startMS + 2})
	got, err := tm.SendStates(t.Context(), nil)
	check(t, err)
	if len(got) != 4 || got[0].ID != held || got[1].ID != held || got[2].ID != waiting {
		t.Fatalf("all open %+v, want held's and waiting's two addressees, oldest first", got)
	}
	if s := statesByTo(got, held)[peer]; s.State != records.SendHeld || s.Reason == nil || *s.Reason != proto.ReasonRate {
		t.Errorf("held at peer %+v", s)
	}
	if s := statesByTo(got, waiting)[peer]; s.State != records.SendAwaiting || s.Kit == nil {
		t.Errorf("waiting at peer %+v, want awaiting with the kit seen", s)
	}
	if s := statesByTo(got, waiting)[coord]; s.State != records.SendRecorded {
		t.Errorf("waiting at coord %+v, want recorded", s)
	}
}

// Plan 00267 Task 5.1: an id that is not this member's own send in main is refused, not found
// when the server has no such event.
func TestSendStatesRefusals(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	w.joinReports(me)
	theirs := w.agentText(peer, "theirs", user(me))
	if _, err := tm.SendStates(t.Context(), &theirs); !isCode(err, exits.CodeUsage) {
		t.Errorf("another's send: %v, want usage", err)
	}
	missing := "$" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := tm.SendStates(t.Context(), &missing); !isCode(err, exits.CodeNotFound) {
		t.Errorf("no such event: %v, want not-found", err)
	}
}
