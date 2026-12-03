package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00271 Task 2.6 (issue #450): `teamchat permalink '<id>'` prints the matrix.to permalink of
// a message this member holds a record of, in the room that record names, with the team's
// server as via, encoded as the digest encodes it (matrixLink).

func (w *world) permalink(a wire.PermalinkArgs) answer {
	w.t.Helper()
	return w.request(w.t.Context(), wire.OpPermalink, a, nil)
}

// permalinkOf is an answer's one permalink record; the test fails on any other answer.
func permalinkOf(t *testing.T, a answer) records.Permalink {
	t.Helper()
	if a.d.Error != nil || len(a.out.recs) != 1 {
		t.Fatalf("permalink = %+v, records %s", a.d.Error, a.out.kinds())
	}
	p, ok := a.out.recs[0].(records.Permalink)
	if !ok {
		t.Fatalf("permalink answered a %s record", a.out.kinds())
	}
	return p
}

// Each store record names its room: a human post delivered from the questions room links there,
// one from the reports room links there, a pending item from the questions room links there, an
// item dropped from main links to main, and this member's own send links to main.
func TestPermalinkLinksEachRecordInItsRoom(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Ledger = append(s.Ledger,
		ledgerItem(evID(5), proto.PurposeQuestions, records.KindHuman, alice(ops), nil),
		ledgerItem(evID(8), proto.PurposeReports, records.KindHuman, alice(ops), nil))
	s.Pending = append(s.Pending, state.Pending{ID: evID(7), Room: proto.PurposeQuestions, Item: records.KindHuman, SentMS: 1, From: alice(ops)})
	w.sendingWith(ops, s)
	w.bounced(ops, 6, proto.ReasonRate)
	own := posted(t, w.say(&ops, "hello", "repo.2"))
	server := paths.ServerName(ops)
	for _, tc := range []struct {
		id, purpose, room string
	}{
		{evID(5), proto.PurposeQuestions, qRoom},
		{evID(8), proto.PurposeReports, reportsRoomOf(ops)},
		{evID(7), proto.PurposeQuestions, qRoom},
		{evID(6), proto.PurposeMain, mainRoom},
		{own, proto.PurposeMain, mainRoom},
	} {
		got := permalinkOf(t, w.permalink(wire.PermalinkArgs{ID: tc.id}))
		want := records.Permalink{Team: ops, ID: tc.id, Room: tc.purpose, URL: matrixLink(tc.room, tc.id, server)}
		if got != want {
			t.Errorf("permalink %s\n got %+v\nwant %+v", tc.id, got, want)
		}
	}
}

// A coordinator's own question is in no store record but in its question index: it links to
// the questions room, the same link the digest gives its line.
func TestPermalinkIsTheDigestsLink(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), w.clk.WallMS())
	got := permalinkOf(t, w.permalink(wire.PermalinkArgs{ID: evID(qOwnEv)}))
	if got.Room != proto.PurposeQuestions || got.URL != qLink(ops, qOwnEv) {
		t.Errorf("a question's permalink %+v, want the digest's link %s", got, qLink(ops, qOwnEv))
	}
}

// A human post the coordinator's index folded into a question, and no store record holds, links
// to the questions room through the index's attachment.
func TestPermalinkOfAFoldedHumanPostIsInQuestions(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), w.clk.WallMS())
	humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", evID(qOwnEv), w.clk.WallMS()+1)
	got := permalinkOf(t, w.permalink(wire.PermalinkArgs{ID: evID(qHumanThreadEv)}))
	if got.Room != proto.PurposeQuestions || got.URL != qLink(ops, qHumanThreadEv) {
		t.Errorf("a folded human post's permalink %+v, want %s", got, qLink(ops, qHumanThreadEv))
	}
}

// --team naming a team other than the message's is refused exit 64 usage, naming the team the
// message is in, never a link into the named team's room.
func TestPermalinkUnderAnotherTeamIsRefused(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, dev := tid(t, "ops"), tid(t, "dev")
	s := w.newStore(ops)
	s.Ledger = append(s.Ledger, ledgerItem(evID(5), proto.PurposeMain, records.KindHuman, alice(ops), nil))
	w.sendingWith(ops, s)
	w.sendingWith(dev, w.newStore(dev))
	if got := permalinkOf(t, w.permalink(wire.PermalinkArgs{ID: evID(5)})); got.Team != ops {
		t.Fatalf("permalink without --team %+v, want team ops", got)
	}
	a := w.permalink(wire.PermalinkArgs{Team: &dev, ID: evID(5)})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeUsage || !strings.Contains(a.d.Error.Message, "ops") || len(a.out.recs) != 0 {
		t.Fatalf("permalink under another team = %+v, records %s", a.d, a.out.kinds())
	}
}

// An id this member holds no record of is exit 23 not-found, naming the team and how to find a
// message's room.
func TestPermalinkOfAnUnknownIDIsNotFound(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.coordinating(ops)
	a := w.permalink(wire.PermalinkArgs{Team: &ops, ID: evID(77)})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotFound || len(a.out.recs) != 0 {
		t.Fatalf("permalink of an unknown id = %+v, records %s", a.d, a.out.kinds())
	}
	if m := a.d.Error.Message; !strings.Contains(m, evID(77)) || !strings.Contains(m, "ops") || !strings.Contains(m, "teamchat status") {
		t.Errorf("the refusal %q does not name the id, the team and the next step", m)
	}
}

// A side room's id comes from the verified roster: while the roster is not verified, a
// questions-room record's link is exit 20 not-ready, not a link to a guessed room; main's needs none.
func TestPermalinkOfASideRoomBeforeTheRosterIsNotReady(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Ledger = append(s.Ledger,
		ledgerItem(evID(5), proto.PurposeQuestions, records.KindHuman, alice(ops), nil),
		ledgerItem(evID(6), proto.PurposeMain, records.KindHuman, alice(ops), nil))
	f := w.add(ops, encodeStore(t, s))
	<-f.running
	a := w.permalink(wire.PermalinkArgs{ID: evID(5)})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotReady {
		t.Fatalf("permalink before the roster = %+v", a.d)
	}
	got := permalinkOf(t, w.permalink(wire.PermalinkArgs{ID: evID(6)}))
	if got.URL != matrixLink(mainRoom, evID(6), paths.ServerName(ops)) {
		t.Errorf("main's permalink before the roster %+v", got)
	}
}

// A question in the questions room this member does not coordinate is one it holds no record
// of: exit 23 not-found, not a link built from another seat's index.
func TestPermalinkOfAQuestionAnotherSeatCoordinatesIsNotFound(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinatingUnder(ops, w.newStore(ops), sendRoster(ops))
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), w.clk.WallMS())
	a := w.permalink(wire.PermalinkArgs{Team: &ops, ID: evID(qOtherEv)})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotFound || len(a.out.recs) != 0 {
		t.Fatalf("permalink of another seat's question = %+v, records %s", a.d, a.out.kinds())
	}
}

// A record in a side room the verified roster does not name has no link: exit 22 untrusted
// (a room is missing), naming the room, pointing at status and a human.
func TestPermalinkInARoomTheRosterDropsIsAMissingRoom(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Ledger = append(s.Ledger, ledgerItem(evID(5), proto.PurposeQuestions, records.KindHuman, alice(ops), nil))
	r := sendRoster(ops)
	r.Rooms.Questions = ""
	w.sendingUnder(ops, s, r)
	a := w.permalink(wire.PermalinkArgs{ID: evID(5)})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeUntrusted || len(a.out.recs) != 0 {
		t.Fatalf("permalink in a dropped room = %+v, records %s", a.d, a.out.kinds())
	}
	if m := a.d.Error.Message; !strings.Contains(m, "questions") || !strings.Contains(m, "run status") || !strings.Contains(m, "tell a human") {
		t.Errorf("the refusal %q does not name the room and the next step", m)
	}
}

// A coordinator whose team has not taken up the questions room yet has no index to read: an
// unknown id is still exit 23 not-found naming the record, never the role refusal of a post.
func TestPermalinkBeforeTheQuestionsRoomIsTakenUpIsNotFound(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sendingUnder(ops, w.newStore(ops), coordinatorRoster(ops))
	a := w.permalink(wire.PermalinkArgs{ID: evID(77)})
	if a.d.Error == nil || a.d.Error.Code != exits.CodeNotFound || !strings.Contains(a.d.Error.Message, "holds no record") {
		t.Fatalf("permalink before the questions room = %+v", a.d)
	}
}
