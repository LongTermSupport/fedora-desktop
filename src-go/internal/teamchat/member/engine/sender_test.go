package engine

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/leakcheck"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/rooms"
)

// roomRecorder keeps every room's id by its purpose as rooms.Converge makes it, so no room a
// test posts to is left unknown.
type roomRecorder struct{ ids map[string]string }

func (*roomRecorder) Intent(string) error { return nil }

func (r *roomRecorder) Record(purpose, id string) error {
	if r.ids == nil {
		r.ids = map[string]string{}
	}
	r.ids[purpose] = id
	return nil
}

// hsTeam is team id's rooms on fakehs, its clock the world's wall clock, with this member
// (agent 1) joined to main, the reports room and the questions room through client.
type hsTeam struct {
	srv                      *fakehs.Server
	client                   *matrix.Client
	main, reports, questions string
}

// roster is sendRoster naming the reports room this server made.
func (h hsTeam) roster(id paths.TeamID) proto.Roster {
	r := sendRoster(id)
	r.Rooms.Reports = h.reports
	return r
}

func (w *world) onHS(id paths.TeamID) hsTeam {
	w.t.Helper()
	return w.onHSUnder(id, sendRoster(id))
}

// onHSUnder is onHS with the rooms converged for roster r.
func (w *world) onHSUnder(id paths.TeamID, r proto.Roster) hsTeam {
	w.t.Helper()
	server := paths.ServerName(id)
	srv := fakehs.New(fakehs.Options{
		ServerName: server, Now: func() time.Time { return time.UnixMilli(w.clk.WallMS()) }, Quirks: fakehs.TuwunelQuirks(),
	})
	check(w.t, srv.Start())
	w.t.Cleanup(func() {
		if err := srv.CheckModelled(); err != nil {
			w.t.Errorf("fakehs: %v", err)
		}
		check(w.t, srv.Close())
	})
	srv.AddUser(proto.AdminLocalpart, "pw", true)
	for _, user := range append(slices.Collect(maps.Keys(r.Members)), alice(id)) {
		local, ok := proto.Localpart(user, server)
		if !ok {
			w.t.Fatalf("%s is not of %s", user, server)
		}
		srv.AddUser(local, "pw", false)
	}
	adminToken, err := srv.MintToken(proto.AdminID(server))
	check(w.t, err)
	admin, err := matrix.NewAdmin(matrix.Config{BaseURL: srv.URL(), Token: adminToken, Clock: noSleep{}})
	check(w.t, err)
	w.t.Cleanup(admin.Close)
	rec := &roomRecorder{}
	r.Rooms = proto.SideRooms{}
	if _, convErr := rooms.Converge(w.t.Context(), admin, rec, rooms.Team{Server: server, Team: id.String(), Roster: r}, proto.RoomIDs{}); convErr != nil {
		w.t.Fatalf("Converge: %v", convErr)
	}
	main, reports, questions := rec.ids[proto.PurposeMain], rec.ids[proto.PurposeReports], rec.ids[proto.PurposeQuestions]
	if main == "" || reports == "" || questions == "" {
		w.t.Fatalf("Converge made rooms %v, want main, reports and questions", rec.ids)
	}
	token, err := srv.MintToken(agent(id, 1))
	check(w.t, err)
	c, err := matrix.NewMember(matrix.Config{BaseURL: srv.URL(), Token: token, Clock: noSleep{}})
	check(w.t, err)
	w.t.Cleanup(c.Close)
	for _, room := range []string{main, reports, questions} {
		if _, err := c.Join(w.t.Context(), room); err != nil {
			w.t.Fatalf("join %s: %v", room, err)
		}
	}
	w.mu.Lock()
	w.mains[id] = main
	w.mu.Unlock()
	f := w.fake(id)
	f.notices.mu.Lock()
	f.notices.hs = c
	f.notices.mu.Unlock()
	return hsTeam{srv: srv, client: c, main: main, reports: reports, questions: questions}
}

// own are this member's message events in main, oldest first: each event's id and content.
func (h hsTeam) own(t *testing.T, self string) []proto.Value {
	t.Helper()
	return h.ownIn(t, h.main, self)
}

// ownIn are this member's message events in room, oldest first.
func (h hsTeam) ownIn(t *testing.T, room, self string) []proto.Value {
	t.Helper()
	page, err := h.client.Messages(t.Context(), room, matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1000})
	check(t, err)
	var out []proto.Value
	for _, raw := range slices.Backward(page.Chunk) {
		v, err := proto.Parse(raw)
		check(t, err)
		typ, okType := v.Get("type")
		sender, okSender := v.Get("sender")
		if okType && okSender && typ.Str() == proto.MessageType && sender.Str() == self {
			out = append(out, v)
		}
	}
	return out
}

// requests counts fakehs's requests of method whose path holds part.
func (h hsTeam) requests(method, part string) int {
	n := 0
	for _, r := range h.srv.Requests() {
		if r.Method == method && strings.Contains(r.Path, part) {
			n++
		}
	}
	return n
}

func eventID(t *testing.T, v proto.Value) string {
	t.Helper()
	id, ok := v.Get("event_id")
	if !ok {
		t.Fatal("an event with no id")
	}
	return id.Str()
}

// SD3-2: an answer lost after the server stored the event is retried by the same txn: one
// event, and the send answers its id.
func TestSD3_2ALostAnswerIsRetriedByItsTxn(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	h := w.onHS(ops)
	w.sending(ops)
	h.srv.Inject(fakehs.Fault{Method: http.MethodPut, Path: "/send/", DropAfter: true})
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	got := h.own(t, agent(ops, 1))
	if len(got) != 1 || eventID(t, got[0]) != id {
		t.Fatalf("main holds %d own events, want one with id %s", len(got), id)
	}
	if n := h.requests(http.MethodPut, "/send/"); n != 2 {
		t.Errorf("%d PUTs, want the lost one and its retry", n)
	}
}

// reordered is content with its members in reverse order: the same JSON value, other bytes.
func reordered(t *testing.T, content []byte) []byte {
	t.Helper()
	v, err := proto.Parse(content)
	check(t, err)
	members := slices.Clone(v.Members())
	slices.Reverse(members)
	return proto.Obj(members...).Compact()
}

// SD3-10: the recovery: a tried send the server already holds (re-serialised with another key
// order) is recorded without a PUT, a tried send it lacks is posted by its txn, and an untried
// one is posted without a search.
func TestSD3_10TheRecoveryFindsTriedSends(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, dev := tid(t, "ops"), tid(t, "dev")
	h := w.onHS(ops)
	c := proto.Composer{Server: paths.ServerName(ops), Self: agent(ops, 1), Roster: sendRoster(ops)}
	out, err := c.Ping(proto.Ping{Verb: "review", To: []string{agent(ops, 3)}, Ref: reviewRef}, "", "review")
	check(t, err)
	// Another device sent it, so main gives it no transaction id and the content decides.
	token, err := h.srv.MintToken(agent(ops, 1))
	check(t, err)
	other, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: token, Clock: noSleep{}})
	check(t, err)
	t.Cleanup(other.Close)
	held, err := other.Send(t.Context(), h.main, proto.MessageType, "tc"+strings.Repeat("9", 32), out.Content.Compact())
	check(t, err)
	origin := w.clk.WallMS()
	w.clk.Advance(5 * time.Second)

	s := w.newStore(ops)
	found := state.Sending{
		Txn: "tc" + strings.Repeat("a", 32), Room: proto.PurposeMain, Kind: state.SendPing, SinceMS: origin, Tried: true,
		Type: proto.MessageType, Content: reordered(t, out.Content.Compact()),
		Ping: &state.SendingPing{Verb: "review", Ref: new(reviewRef), To: []string{agent(ops, 3)}, TimeoutMS: 600_000},
	}
	lacking := queuedText(w, ops, 1)
	lacking.Tried = true
	untried := queuedText(w, ops, 2)
	s.Outbox.Sending = []state.Sending{found, lacking, untried}
	f := w.sendingWith(ops, s)
	w.until(w.sendsLeft(ops))
	if got := f.notices.sent(); !slices.Equal(got, []string{lacking.Txn, untried.Txn}) {
		t.Errorf("posted %v, want only the lacking and the untried sends", got)
	}
	pings := w.store(ops).Outbox.Pings
	if len(pings) != 1 || pings[0].ID != held || pings[0].SentMS != origin || pings[0].DueMS != origin+600_000 {
		t.Errorf("the recovered ping = %+v, want %s sent at %d", pings, held, origin)
	}
	if r := f.notices.owned()[held]; r.Verb != "review" || r.Sender != agent(ops, 1) {
		t.Errorf("the recovered ping's own send = %+v", r)
	}
	if n := len(h.own(t, agent(ops, 1))); n != 3 {
		t.Errorf("main holds %d own events, want 3", n)
	}

	hd := w.onHS(dev)
	d := w.newStore(dev)
	d.Outbox.Sending = []state.Sending{queuedText(w, dev, 3)}
	w.sendingWith(dev, d)
	w.until(w.sendsLeft(dev))
	if n := hd.requests(http.MethodGet, "/messages"); n != 0 {
		t.Errorf("an untried send was searched for: %d reads", n)
	}
}

// postedElsewhere is content posted to room by agent 1 of id from another device, which the
// server then gives no transaction id: its event id.
func postedElsewhere(t *testing.T, h hsTeam, id paths.TeamID, room string, content []byte) string {
	t.Helper()
	token, err := h.srv.MintToken(agent(id, 1))
	check(t, err)
	other, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: token, Clock: noSleep{}})
	check(t, err)
	t.Cleanup(other.Close)
	ev, err := other.Send(t.Context(), room, proto.MessageType, "tc"+strings.Repeat("8", 32), content)
	check(t, err)
	return ev
}

// triedReport is report text of team id marked tried under txn, composed against roster r.
func triedReport(t *testing.T, id paths.TeamID, r proto.Roster, text, txn string, sinceMS int64) state.Sending {
	t.Helper()
	c := proto.Composer{Server: paths.ServerName(id), Self: agent(id, 1), Roster: r}
	out, err := c.Report(text)
	check(t, err)
	return state.Sending{
		Txn: txn, Room: proto.PurposeReports, Kind: state.SendReport, SinceMS: sinceMS, Tried: true,
		Type: proto.MessageType, Content: out.Content.Compact(),
	}
}

// SD3-10 for the reports room (n3f-D16): a tried report the server already holds, put by another
// device so that it carries no transaction id, is found in the reports room and recorded posted
// under the new token, never put again; a tried report it lacks is posted by its txn. Neither
// touches main's anchor or the resolver's own sends.
func TestSD3_10TheRecoveryFindsATriedReport(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	h := w.onHS(ops)
	r := h.roster(ops)
	found := triedReport(t, ops, r, reportText, "tc"+strings.Repeat("b", 32), w.clk.WallMS())
	postedElsewhere(t, h, ops, h.reports, reordered(t, found.Content))
	w.clk.Advance(5 * time.Second)
	lacking := triedReport(t, ops, r, "Tests still pass\nAll 13 of them.", "tc"+strings.Repeat("c", 32), w.clk.WallMS())

	s := w.newStore(ops)
	s.Outbox.Sending = []state.Sending{found, lacking}
	f := w.sendingUnder(ops, s, r)
	w.until(w.sendsLeft(ops))
	if got := f.notices.sent(); !slices.Equal(got, []string{lacking.Txn}) {
		t.Errorf("posted %v, want only the report the server lacks", got)
	}
	if n := len(h.ownIn(t, h.reports, agent(ops, 1))); n != 2 {
		t.Errorf("the reports room holds %d own events, want 2: the found report once and the lacking one", n)
	}
	if n := len(h.own(t, agent(ops, 1))); n != 0 {
		t.Errorf("main holds %d own events, want none", n)
	}
	st := w.store(ops)
	if st.Outbox.LastSent != nil || len(st.Outbox.Pings) != 0 || len(f.notices.owned()) != 0 {
		t.Errorf("a recovered report touched main's bookkeeping: last_sent %v, pings %d, own sends %v",
			st.Outbox.LastSent, len(st.Outbox.Pings), f.notices.owned())
	}
}

// A read of the reports room the homeserver forbids finds no report there: the recovery ends, and
// the sender's own verification decides the report (here it is posted, as the room verifies).
func TestTheRecoveryTakesAForbiddenReportsReadAsNotFound(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	h := w.onHS(ops)
	r := h.roster(ops)
	tried := triedReport(t, ops, r, reportText, "tc"+strings.Repeat("d", 32), w.clk.WallMS())
	h.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: "/messages", Status: http.StatusForbidden, Body: []byte(`{"errcode":"M_FORBIDDEN","error":"not joined"}`)})
	s := w.newStore(ops)
	s.Outbox.Sending = []state.Sending{tried}
	f := w.sendingUnder(ops, s, r)
	w.until(w.sendsLeft(ops))
	if got := f.notices.sent(); !slices.Equal(got, []string{tried.Txn}) {
		t.Errorf("posted %v, want the report by its txn", got)
	}
}

// A read of the reports room that fails otherwise is the recovery's failure, as main's is: the
// report waits, unposted.
func TestTheRecoveryReturnsAFailedReportsRead(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	h := w.onHS(ops)
	r := h.roster(ops)
	s := w.newStore(ops)
	s.Outbox.Sending = []state.Sending{triedReport(t, ops, r, reportText, "tc"+strings.Repeat("e", 32), w.clk.WallMS())}
	f := w.add(ops, encodeStore(t, s))
	<-f.running
	f.notices.set(r)
	h.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: "/messages", Status: http.StatusBadGateway})
	if err := w.e.RecoverSends(t.Context(), ops, f.notices); err == nil {
		t.Fatal("a failed read of the reports room recovered")
	}
	if len(f.notices.sent()) != 0 || len(w.store(ops).Outbox.Sending) != 1 {
		t.Fatal("a report was posted or removed before its recovery")
	}
}

// A tried report or questions post with no roster to name its room fails the recovery rather
// than leave a send that may be held to be put again.
func TestTheRecoveryRefusesATriedSendItCannotLookFor(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	for _, c := range []struct {
		team   string
		room   string
		roster bool
	}{
		{"ops", proto.PurposeReports, false},
		{"dev", proto.PurposeQuestions, false},
	} {
		id := tid(t, c.team)
		r := sendRoster(id)
		sending := triedReport(t, id, r, reportText, "tc"+strings.Repeat("f", 32), w.clk.WallMS())
		sending.Room = c.room
		s := w.newStore(id)
		s.Outbox.Sending = []state.Sending{sending}
		f := w.add(id, encodeStore(t, s))
		<-f.running
		if c.roster {
			f.notices.set(r)
		}
		if err := w.e.RecoverSends(t.Context(), id, f.notices); err == nil {
			t.Errorf("a tried send to %s (roster %v): the recovery passed", c.room, c.roster)
		}
	}
}

// project_room_default: a queued send to a room this link does not post to is refused at its
// post, never posted to main; the main send behind it goes on.
func TestAQueuedSendToAnUnpostedRoomIsNotPostedToMain(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	question := queuedText(w, ops, 1)
	question.Room = proto.PurposeQuestions
	after := queuedText(w, ops, 2)
	s.Outbox.Sending = []state.Sending{question, after}
	f := w.sendingWith(ops, s)
	w.until(w.sendsLeft(ops))
	if got := f.notices.sent(); !slices.Equal(got, []string{after.Txn}) {
		t.Fatalf("posted %v, want only the main send", got)
	}
	if got := f.notices.sentRooms(); !slices.Equal(got, []string{mainRoom}) {
		t.Errorf("the sends went to %v", got)
	}
}

// A recovery whose read fails is the team's to retry: the sends wait, untouched.
func TestARecoveryThatFailsLeavesTheSendsWaiting(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	tried := queuedText(w, ops, 1)
	tried.Tried = true
	s.Outbox.Sending = []state.Sending{tried}
	f := w.add(ops, encodeStore(t, s))
	<-f.running
	f.notices.set(sendRoster(ops))
	f.notices.mu.Lock()
	f.notices.messagesErr = matrix.StatusError("GET", "/messages", 502, "")
	f.notices.mu.Unlock()
	if err := w.e.RecoverSends(t.Context(), ops, f.notices); err == nil {
		t.Fatal("a failed read recovered")
	}
	w.e.SetHealth(ops, up(startWall))
	if len(f.notices.sent()) != 0 || len(w.store(ops).Outbox.Sending) != 1 {
		t.Fatal("a send was posted before its recovery")
	}
	f.notices.mu.Lock()
	f.notices.messagesErr = nil
	f.notices.mu.Unlock()
	w.recover(ops, f)
	w.until(w.sendsLeft(ops))
	if got := f.notices.sent(); !slices.Equal(got, []string{tried.Txn}) {
		t.Errorf("posted %v", got)
	}
}

// newDevice gives team id's member a new token, which fakehs makes a new device, as a reissue
// does; the member's sends and reads go through it from now on.
func (w *world) newDevice(id paths.TeamID, h hsTeam) {
	w.t.Helper()
	token, err := h.srv.MintToken(agent(id, 1))
	check(w.t, err)
	c, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: token, Clock: noSleep{}})
	check(w.t, err)
	w.t.Cleanup(c.Close)
	f := w.fake(id)
	f.notices.mu.Lock()
	f.notices.hs, f.notices.token = c, token
	f.notices.mu.Unlock()
}

// lastSent is team id's last_sent as its store holds it, "" for none.
func (w *world) lastSent(id paths.TeamID) string {
	w.t.Helper()
	if last := w.store(id).Outbox.LastSent; last != nil {
		return *last
	}
	return ""
}

// n3d-D4 (review A M1): the recovery reads main back to the last send recorded as posted and
// matches only the events newer than it, by transaction id where the server gives one: an
// identical send posted earlier is never taken for a tried one, under the same device or a new
// one, so both reach main once.
func TestN3dD4TheRecoveryIsAnchoredOnTheLastPosted(t *testing.T) {
	for _, newDevice := range []bool{false, true} {
		t.Run(fmt.Sprintf("new device %t", newDevice), func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			h := w.onHS(ops)
			f := w.sending(ops)
			w.e.SetHealth(ops, team.Health{Down: true})
			queued(t, w.say(&ops, "ok", "repo.2"))
			w.clk.Advance(61 * time.Second)
			queued(t, w.say(&ops, "ok", "repo.2"))
			f.notices.mu.Lock()
			f.notices.sendErrs = []error{nil, matrix.StatusError("PUT", "/send", 502, "")}
			f.notices.mu.Unlock()
			w.e.SetHealth(ops, up(w.clk.WallMS()))
			check(t, w.clk.AwaitDueFrom(t.Context(), retryHold, "(*Engine).holdLocked"))
			first := h.own(t, agent(ops, 1))
			if len(first) != 1 {
				t.Fatalf("main holds %d own events before the recovery, want the first send", len(first))
			}
			if got := w.lastSent(ops); got != eventID(t, first[0]) {
				t.Fatalf("last_sent = %q, want %s", got, eventID(t, first[0]))
			}
			if newDevice {
				w.newDevice(ops, h)
			}
			w.recover(ops, f)
			w.clk.Advance(retryHold)
			w.until(w.sendsLeft(ops))
			got := h.own(t, agent(ops, 1))
			if len(got) != 2 || eventID(t, got[0]) == eventID(t, got[1]) {
				t.Fatalf("main holds %d own events, want both sends", len(got))
			}
			if last := w.lastSent(ops); last != eventID(t, got[1]) {
				t.Errorf("last_sent = %q, want the second send's %s", last, eventID(t, got[1]))
			}
		})
	}
}

// n3d-D4 (review A M3): a send whose answer was lost, then a new token (a new device) before its
// retry: the sender recovers under the new token before it posts, so main holds the send once.
func TestN3dD4ANewTokenRecoversBeforeTheRetry(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	h := w.onHS(ops)
	w.sending(ops)
	w.e.SetHealth(ops, team.Health{Down: true})
	queued(t, w.say(&ops, "hello", "repo.2"))
	// The client's three tries by the txn all land and lose their answer.
	h.srv.Inject(fakehs.Fault{Method: http.MethodPut, Path: "/send/", DropAfter: true, Times: 3})
	w.e.SetHealth(ops, up(startWall))
	check(t, w.clk.AwaitDueFrom(t.Context(), retryHold, "(*Engine).holdLocked"))
	w.newDevice(ops, h)
	w.clk.Advance(retryHold)
	w.until(w.sendsLeft(ops))
	if got := h.own(t, agent(ops, 1)); len(got) != 1 {
		t.Fatalf("main holds %d own events, want the send once", len(got))
	}
	if n := h.requests(http.MethodPut, "/send/"); n != 3 {
		t.Errorf("%d PUTs, want only the three tries whose answers were lost", n)
	}
}

// n3d-D4 (review A m1): the recovery reads back past one page, to the anchor: a tried send
// whose event is 120 events back is found, not put again.
func TestN3dD4TheRecoveryReadsBackToTheAnchor(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	h := w.onHS(ops)
	text := func(i int) []byte {
		c := proto.Composer{Server: paths.ServerName(ops), Self: agent(ops, 1), Roster: sendRoster(ops)}
		out, err := c.Text(proto.Text{To: []string{agent(ops, 2)}, Text: fmt.Sprintf("filler %d", i)}, "", "filler")
		check(t, err)
		return out.Content.Compact()
	}
	anchor, err := h.client.Send(t.Context(), h.main, proto.MessageType, "tc"+strings.Repeat("8", 32), text(-1))
	check(t, err)
	tried := queuedText(w, ops, 1)
	tried.Tried = true
	token, err := h.srv.MintToken(agent(ops, 1))
	check(t, err)
	other, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: token, Clock: noSleep{}})
	check(t, err)
	t.Cleanup(other.Close)
	found, err := other.Send(t.Context(), h.main, proto.MessageType, "tc"+strings.Repeat("7", 32), tried.Content)
	check(t, err)
	for i := range 120 {
		_, err := h.client.Send(t.Context(), h.main, proto.MessageType, fmt.Sprintf("tc%032x", 0x100+i), text(i))
		check(t, err)
	}
	s := w.newStore(ops)
	s.Outbox.LastSent = &anchor
	s.Outbox.Sending = []state.Sending{tried}
	f := w.sendingWith(ops, s)
	w.until(w.sendsLeft(ops))
	if got := f.notices.sent(); len(got) != 0 {
		t.Errorf("the found send was put again: %v", got)
	}
	if last := w.lastSent(ops); last != found {
		t.Errorf("last_sent = %q, want the found %s", last, found)
	}
}

// busy posts n texts from agent 2 of team id into room: another member's traffic, newer than
// anything this member posted before.
func busy(t *testing.T, h hsTeam, id paths.TeamID, room string, n int) {
	t.Helper()
	token, err := h.srv.MintToken(agent(id, 2))
	check(t, err)
	c, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: token, Clock: noSleep{}})
	check(t, err)
	t.Cleanup(c.Close)
	adminToken, err := h.srv.MintToken(proto.AdminID(paths.ServerName(id)))
	check(t, err)
	admin, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: adminToken, Clock: noSleep{}})
	check(t, err)
	t.Cleanup(admin.Close)
	if membership, err := admin.Membership(t.Context(), room, agent(id, 2)); err != nil || membership != "join" {
		check(t, admin.Invite(t.Context(), room, agent(id, 2)))
		_, err = c.Join(t.Context(), room)
		check(t, err)
	}
	comp := proto.Composer{Server: paths.ServerName(id), Self: agent(id, 2), Roster: sendRoster(id)}
	for i := range n {
		out, err := comp.Text(proto.Text{To: []string{agent(id, 1)}, Text: fmt.Sprintf("busy %d", i)}, "", "busy")
		check(t, err)
		_, err = c.Send(t.Context(), room, proto.MessageType, fmt.Sprintf("tc%032x", 0x1000+i), out.Content.Compact())
		check(t, err)
	}
}

// Plan 00267 Task 8.1 (the page-cap review, cap 2): a tried send with 600 of another member's
// events after it, past the old 500-event window, is found through a read of this member's own
// events and recorded posted, never put again as a duplicate; in main behind its anchor, and in
// the reports room, which has none.
func TestTheRecoveryFindsATriedSendPastFiveHundredEvents(t *testing.T) {
	for _, room := range []string{proto.PurposeMain, proto.PurposeReports} {
		t.Run(room, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			h := w.onHS(ops)
			r := h.roster(ops)
			s := w.newStore(ops)
			tried := queuedText(w, ops, 1)
			target := h.main
			if room == proto.PurposeReports {
				tried = triedReport(t, ops, r, reportText, "tc"+strings.Repeat("b", 32), w.clk.WallMS())
				target = h.reports
			} else {
				anchor, err := h.client.Send(t.Context(), h.main, proto.MessageType, "tc"+strings.Repeat("8", 32), queuedText(w, ops, 9).Content)
				check(t, err)
				s.Outbox.LastSent = &anchor
			}
			tried.Tried = true
			found := postedElsewhere(t, h, ops, target, tried.Content)
			busy(t, h, ops, target, 600)
			s.Outbox.Sending = []state.Sending{tried}
			f := w.sendingUnder(ops, s, r)
			w.until(w.sendsLeft(ops))
			if got := f.notices.sent(); len(got) != 0 {
				t.Errorf("the tried send 600 events back was put again: %v", got)
			}
			if n := len(h.ownIn(t, target, agent(ops, 1))); n != map[string]int{proto.PurposeMain: 2, proto.PurposeReports: 1}[room] {
				t.Errorf("the %s room holds %d own events: the tried send was posted twice", room, n)
			}
			if room == proto.PurposeMain && w.lastSent(ops) != found {
				t.Errorf("last_sent = %q, want the found %s", w.lastSent(ops), found)
			}
		})
	}
}

// quiet waits until every other goroutine is blocked: the engine has done all it will do
// without the clock or the test (leakcheck.Drive's step runs only then).
func quiet(t *testing.T) {
	t.Helper()
	idle := false
	leakcheck.Drive(t, func() bool { return idle }, func() { idle = true })
}

// n3d-D1: a send held after a transient failure is posted at the team's next answered sync, with
// the clock short of retryHold; a sync answered before the failure was read does not lift the
// hold; with no sync, the hold's timer posts it.
func TestN3dD1ANewerSyncLiftsTheRetryHold(t *testing.T) {
	for _, lift := range []string{"a newer sync", "the timer"} {
		t.Run(lift, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.sending(ops)
			w.e.SetHealth(ops, team.Health{Down: true})
			queued(t, w.say(&ops, "while down", "repo.2"))
			f.notices.mu.Lock()
			f.notices.sendErrs = []error{matrix.StatusError("PUT", "/send", 502, "")}
			f.notices.mu.Unlock()
			release := f.notices.holdAnswers()
			w.e.SetHealth(ops, up(startWall))
			waitFor(w, func() bool { return len(f.notices.sent()) == 1 })
			// A sync answered while the PUT is in flight, before its failure is read.
			w.e.SetHealth(ops, up(startWall+1))
			f.notices.mu.Lock()
			f.notices.gate = nil
			f.notices.mu.Unlock()
			release()
			w.awaitDue(retryHold)
			quiet(t)
			if got := f.notices.sent(); len(got) != 1 {
				t.Fatalf("a sync answered before the failure lifted the hold: posts %v", got)
			}
			if lift == "a newer sync" {
				w.e.SetHealth(ops, up(startWall+2))
			} else {
				w.clk.Advance(retryHold)
			}
			w.until(w.sendsLeft(ops))
			if got := f.notices.sent(); len(got) != 2 || got[0] != got[1] {
				t.Errorf("posts %v, want the one txn twice", got)
			}
		})
	}
}
