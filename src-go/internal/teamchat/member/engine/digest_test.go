package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00271 Phase 2 (issue #450): `questions --digest` links each waiting question to its
// thread, splits into numbered parts between lines and never cuts one, and refuses before
// posting anything a digest the hour's report allowance cannot hold.

// qLink is the matrix.to permalink of event n in the questions room of team ops.
func qLink(ops paths.TeamID, n int) string {
	return "https://matrix.to/#/" + qRoom + "/" + evID(n) + "?via=" + paths.ServerName(ops)
}

// waitingQuestions folds k questions of agent 1, each waiting on the humans, the oldest first,
// each with its thread's opener folded: question i is event qOwnEv+100*i, its opener the next.
func waitingQuestions(t *testing.T, w *world, f *fakeTeam, ops paths.TeamID, k int) {
	t.Helper()
	now := w.clk.WallMS()
	for i := range k {
		ts := now - int64(k-i)*60_000
		countQuestion(t, f, ops, evID(qOwnEv+100*i), agent(ops, 1), ts)
		threadFold(t, f, ops, proto.ThreadPost{N: int64(i + 1), Text: openerText(int64(i + 1)), Note: true}, evID(qOwnEv+100*i+1), ts)
	}
}

// sentBodies are the bodies of every content the team's homeserver was sent, in order.
func sentBodies(t *testing.T, f *fakeTeam) []string {
	t.Helper()
	var out []string
	for i := range len(f.notices.sent()) {
		out = append(out, sentContent(t, f, i).Body)
	}
	return out
}

// Task 2.1: each waiting question's line carries its number, age, headline and the permalink to
// its thread in the questions room, with the team's server as via; no text beyond the headline.
func TestDigestLinksEachWaitingQuestionToItsThread(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent" {
		t.Fatalf("--digest = %v, records %s", d.d.Error, d.out.kinds())
	}
	body := sentContent(t, f, 0).Body
	lines := strings.Split(body, "\n")
	want := []string{
		"**Waiting on you: 2 questions**",
		"❓ Q1 (2m): Which licence for the docs? [open thread](<" + qLink(ops, qOwnEv+1) + ">)",
		"❓ Q2 (1m): Which licence for the docs? [open thread](<" + qLink(ops, qOwnEv+101) + ">)",
		digestAsk,
	}
	if !slices.Equal(lines, want) {
		t.Errorf("the digest\n got %q\nwant %q", lines, want)
	}
	for _, text := range []string{"Context:", "Question:", "MIT", "Why a human"} {
		if strings.Contains(body, text) {
			t.Errorf("the digest carries question text %q: %q", text, body)
		}
	}
}

// A link to a question's root opens the message, not its thread, in a client that opens a thread
// only for a post inside it (Lightning, issue #506): each line links to its thread's latest post.
func TestDigestLinksIntoTheThreadsLatestPost(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	threadFold(t, f, ops, proto.ThreadPost{N: 1, Text: "Still need this."}, evID(qOwnEv+2), w.clk.WallMS())
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil {
		t.Fatalf("--digest = %v", d.d.Error)
	}
	lines := strings.Split(sentContent(t, f, 0).Body, "\n")
	want := map[string]string{"❓ Q1 ": qLink(ops, qOwnEv+2), "❓ Q2 ": qLink(ops, qOwnEv+101)}
	for prefix, link := range want {
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
		if i < 0 || !strings.HasSuffix(lines[i], "(<"+link+">)") {
			t.Errorf("the digest = %q, want the line %q... linking %s", lines, prefix, link)
		}
	}
}

// The digest never links a question's root (the owner's report on issue #506): a waiting
// question whose thread holds no post (asked before ask-human posted openers) gets its quiet
// opener first, with its own sent record, and its line links to that opener.
func TestDigestOpensAnEmptyThreadAndLinksItsOpener(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), w.clk.WallMS()-30_000)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent,sent" {
		t.Fatalf("--digest = %v, records %s", d.d.Error, d.out.kinds())
	}
	sent := recordsOf[records.Sent](d)
	opener := sentContent(t, f, 0)
	if sent[0].ID == nil || opener.Rel.RelType != "m.thread" || opener.Rel.EventID != evID(qOwnEv+100) || opener.MsgType != proto.MsgNotice || len(opener.mentioned()) != 0 {
		t.Fatalf("the first send = %+v (record %+v), want Q2's quiet opener", opener, sent[0])
	}
	lines := strings.Split(sentContent(t, f, 1).Body, "\n")
	want := map[string]string{"❓ Q1 ": qLink(ops, qOwnEv+1), "❓ Q2 ": "https://matrix.to/#/" + qRoom + "/" + *sent[0].ID + "?via=" + paths.ServerName(ops)}
	for prefix, link := range want {
		i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
		if i < 0 || !strings.HasSuffix(lines[i], "(<"+link+">)") {
			t.Errorf("the digest = %q, want the line %q... linking %s", lines, prefix, link)
		}
	}
	if strings.Contains(sentContent(t, f, 1).Body, evID(qOwnEv+100)+"?") {
		t.Errorf("the digest links Q2's root: %q", lines)
	}
}

// digestLineOf is the line of question name (e.g. "Q2") in body, "" for none.
func digestLineOf(body, name string) string {
	for l := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(l, digestEmoji+" "+name+" ") {
			return l
		}
	}
	return ""
}

// A question whose own opener is placed but not echoed yet (ask-human's, still queued or in
// flight) is not opened a second time: the digest posts the report alone, and the question's
// line says its thread opens shortly (issue #506 review 1).
func TestDigestDoesNotOpenAThreadWhoseOpenerIsOnItsWay(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	unechoed := evID(qOwnEv + 150)
	s.Outbox.QuestionsUnechoed = &unechoed
	f := w.coordinatingOver(ops, s)
	waitingQuestions(t, w, f, ops, 1)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), w.clk.WallMS()-30_000)
	f.q.mu.Lock()
	err := f.q.idx.PlaceThread("txn-opener", agent(ops, 1), proto.PlacedThread{N: 2, ReplyTo: evID(qOwnEv + 100)})
	f.q.mu.Unlock()
	check(t, err)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent" || len(f.notices.sent()) != 1 {
		t.Fatalf("--digest = %v, records %s, sends %d, want the report alone", d.d.Error, d.out.kinds(), len(f.notices.sent()))
	}
	if l := digestLineOf(sentContent(t, f, 0).Body, "Q2"); !strings.Contains(l, "opens shortly") {
		t.Errorf("Q2's line = %q, want its thread opening shortly", l)
	}
}

// An opener placed but no longer on its way (the sender dropped it: no `sending` entry, no post
// awaiting its echo) does not hold its thread shut for the rest of the run: the digest opens it
// (issue #506 review 2, F1).
func TestDigestOpensAThreadWhoseOpenerWasDropped(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), w.clk.WallMS()-30_000)
	f.q.mu.Lock()
	err := f.q.idx.PlaceThread("txn-dropped", agent(ops, 1), proto.PlacedThread{N: 2, ReplyTo: evID(qOwnEv + 100)})
	f.q.mu.Unlock()
	check(t, err)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent,sent" || len(f.notices.sent()) != 2 {
		t.Fatalf("--digest = %v, records %s, sends %d, want Q2's opener then the report", d.d.Error, d.out.kinds(), len(f.notices.sent()))
	}
	if l := digestLineOf(sentContent(t, f, 1).Body, "Q2"); !strings.Contains(l, "(<https://matrix.to/") {
		t.Errorf("Q2's line = %q, want a link to its opener", l)
	}
}

// The openers are checked with the digest before any is sent (issue #506 review 2): when the
// send bucket holds the report alone, no opener is posted, the report is, and the empty
// thread's line says it opens shortly.
func TestDigestLeavesOutAnOpenerTheSendRateCannotTake(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Outbox.Gate = state.Gate{Credit: 60_000, AtMS: w.clk.WallMS(), Recent: []state.GateKey{}}
	f := w.coordinatingOver(ops, s)
	waitingQuestions(t, w, f, ops, 1)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), w.clk.WallMS()-30_000)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent" || len(f.notices.sent()) != 1 {
		t.Fatalf("--digest = %v, records %s, sends %d, want the report alone", d.d.Error, d.out.kinds(), len(f.notices.sent()))
	}
	body := sentContent(t, f, 0).Body
	if !strings.HasPrefix(body, "**Waiting on you") || !strings.Contains(digestLineOf(body, "Q2"), "opens shortly") {
		t.Errorf("the send = %q, want the digest with Q2 opening shortly", body)
	}
}

// A digest a limit refuses posts no opener either: the refusal leaves nothing posted.
func TestDigestRefusedPostsNoOpener(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	now := w.clk.WallMS()
	limit := proto.DefaultLimits().ReportPerHour
	used := make([]int64, 0, limit)
	for i := range limit {
		used = append(used, now-(limit-i)*60_000)
	}
	f := w.coordinatingOver(ops, w.withReportTimes(ops, used...))
	waitingQuestions(t, w, f, ops, 1)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), now-30_000)
	refusedCode(t, "a digest the hour cannot hold", w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil).d, exits.CodeReportRate)
	if n := len(f.notices.sent()); n != 0 {
		t.Errorf("a refused digest posted %d sends: %q", n, sentBodies(t, f))
	}
}

// threadFold folds agent 1's post p in its question's thread as event id, posted at ts.
func threadFold(t *testing.T, f *fakeTeam, ops paths.TeamID, p proto.ThreadPost, id string, ts int64) {
	t.Helper()
	f.q.mu.Lock()
	defer f.q.mu.Unlock()
	out, err := proto.Composer{Server: paths.ServerName(ops), Self: agent(ops, 1), Roster: coordinatorRoster(ops), Questions: f.q.idx}.Thread(p)
	check(t, err)
	dc, reason := proto.DecodeContent(out.Content, proto.QuestionKeys)
	if reason != "" {
		t.Fatal(reason)
	}
	ev := proto.Event{ID: id, Type: proto.MessageType, Sender: agent(ops, 1), OriginTs: ts}
	if !f.q.idx.Feed(proto.Verdict{Outcome: proto.Index, Event: ev, Content: dc}) {
		t.Fatal("the thread post was not folded")
	}
}

// What the human taps is the HTML: each line's link is an `<a href>` to its question's thread,
// named in plain words, and no id is shown as text (the coordinator skill's shape, section 4).
func TestDigestLinksEachLineInTheHTML(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	if d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil); d.d.Error != nil {
		t.Fatalf("--digest = %v", d.d.Error)
	}
	html := sentContent(t, f, 0).Formatted
	for _, n := range []int{qOwnEv + 1, qOwnEv + 101} {
		if a := `<a href="` + qLink(ops, n) + `">open thread</a>`; !strings.Contains(html, a) {
			t.Errorf("the HTML has no %s\n in %q", a, html)
		}
	}
	if got := strings.Count(html, "matrix.to"); got != 2 {
		t.Errorf("matrix.to is in the HTML %d times, want once per line, inside its href: %q", got, html)
	}
	if strings.Contains(html, ">"+qLink(ops, qOwnEv+1)) || strings.Contains(html, ">"+qRoom) {
		t.Errorf("the HTML shows a link's ids as text: %q", html)
	}
}

// A question not yet in the questions room (no event id, or a roster naming no questions room)
// has no link: its line says so instead of linking nowhere.
func TestDigestLineOfAQuestionNotPostedYet(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	r := coordinatorRoster(ops)
	r.Rooms.Questions = ""
	st := sendTeam{id: ops, roster: r, self: agent(ops, 1), anchors: proto.Anchors{Server: paths.ServerName(ops)}}
	f.q.mu.Lock()
	lines := digestLines(st, f.q.idx, nil, w.clk.WallMS())
	f.q.mu.Unlock()
	if len(lines) != 1 || lines[0].text != "❓ Q1 (1m): Which licence for the docs? (not posted yet)" {
		t.Errorf("the line of a question with no thread = %+v", lines)
	}
}

// The link's ids are written as a URI fragment's path segments: what RFC 3986 allows there stays
// as it is (so `!`, `$` and `:` do), anything else is percent-encoded.
func TestMatrixLinkEncodesOnlyWhatAFragmentSegmentCannotHold(t *testing.T) {
	cases := []struct{ room, event, server, want string }{
		{"!abc:example.org", "$ev:example.org", "example.org", "https://matrix.to/#/!abc:example.org/$ev:example.org?via=example.org"},
		{"!a/b?c#d%", "$e f", "s.example", "https://matrix.to/#/!a%2Fb%3Fc%23d%25/$e%20f?via=s.example"},
		{"!a-b_c.d~e'(f)*+,;=@", "$AbC-_09", "ops.teamchat.internal", "https://matrix.to/#/!a-b_c.d~e'(f)*+,;=@/$AbC-_09?via=ops.teamchat.internal"},
	}
	for _, c := range cases {
		if got := matrixLink(c.room, c.event, c.server); got != c.want {
			t.Errorf("matrixLink(%q, %q, %q) = %q, want %q", c.room, c.event, c.server, got, c.want)
		}
	}
}

// digestLinesOf are n lines "Qi " padded with x to the given lengths.
func digestLinesOf(lengths ...int) []digestLine {
	var out []digestLine
	for i, l := range lengths {
		name := proto.QuestionName(i+1) + " "
		out = append(out, digestLine{n: int64(i + 1), text: name + strings.Repeat("x", l-len(name))})
	}
	return out
}

// Task 2.2 at the boundary: a digest of exactly the report limit is one part with no number; one
// byte more is two numbered parts, each within the limit, split between lines in order, every
// line whole; a line no part can hold is refused naming its question.
func TestDigestPartsAtTheBoundary(t *testing.T) {
	ops := tid(t, "ops")
	const head, tail = "**Waiting on you: 2 questions", "**"
	fill := proto.MaxReportBody - len(head+tail) - 3 - len(digestAsk) - 700
	exact := digestLinesOf(700, fill)
	parts, err := digestParts(ops, exact)
	check(t, err)
	if len(parts) != 1 || len(parts[0]) != proto.MaxReportBody || parts[0] != head+tail+"\n"+exact[0].text+"\n"+exact[1].text+"\n"+digestAsk {
		t.Fatalf("a digest of exactly the limit = %d parts, %q", len(parts), parts)
	}
	over := digestLinesOf(700, fill+1)
	parts, err = digestParts(ops, over)
	check(t, err)
	want := []string{
		head + " (1/2)" + tail + "\n" + over[0].text + "\n" + digestAsk,
		head + " (2/2)" + tail + "\n" + over[1].text + "\n" + digestAsk,
	}
	if !slices.Equal(parts, want) {
		t.Fatalf("one byte over the limit = %q, want two numbered parts", parts)
	}
	for _, p := range parts {
		if len(p) > proto.MaxReportBody {
			t.Errorf("a part of %d bytes is over the limit", len(p))
		}
	}
	_, err = digestParts(ops, digestLinesOf(10, proto.MaxReportBody))
	xe, ok := errors.AsType[*exits.Error](err)
	if !ok || xe.Code != exits.CodeBody || !strings.Contains(xe.Message, "Q2") || !strings.Contains(xe.Message, "teamchat retitle") {
		t.Fatalf("a line no part can hold = %v, want 10 body naming Q2 and the fix", err)
	}
}

// Task 2.2 through the verb: a digest past the limit is posted as numbered parts, one sent
// record each, every waiting question's line once and in order, never `and K more`.
func TestDigestPostsNumberedPartsNeverCut(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	const k = 12
	waitingQuestions(t, w, f, ops, k)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil {
		t.Fatalf("--digest = %v, records %s", d.d.Error, d.out.kinds())
	}
	bodies := sentBodies(t, f)
	if len(bodies) < 2 || len(recordsOf[records.Sent](d)) != len(bodies) {
		t.Fatalf("%d parts sent, records %s; want two or more, a sent record each", len(bodies), d.out.kinds())
	}
	var got []string
	for i, b := range bodies {
		lines := strings.Split(b, "\n")
		if head := fmt.Sprintf("**Waiting on you: 12 questions (%d/%d)**", i+1, len(bodies)); lines[0] != head {
			t.Errorf("part %d's headline = %q, want %q", i+1, lines[0], head)
		}
		if len(b) > proto.MaxReportBody || strings.Contains(b, "more") || lines[len(lines)-1] != digestAsk {
			t.Errorf("part %d is %d bytes, cut or without its closing line: %q", i+1, len(b), b)
		}
		got = append(got, lines[1:len(lines)-1]...)
	}
	if len(got) != k {
		t.Fatalf("%d lines across the parts, want %d", len(got), k)
	}
	for i, l := range got {
		if !strings.HasPrefix(l, "❓ "+proto.QuestionName(i+1)+" (") || !strings.HasSuffix(l, " [open thread](<"+qLink(ops, qOwnEv+100*i+1)+">)") {
			t.Errorf("line %d = %q", i+1, l)
		}
	}
	if rooms := f.notices.sentRooms(); slices.ContainsFunc(rooms, func(r string) bool { return r != reportsRoomOf(ops) }) {
		t.Errorf("a part went to %v, want the reports room alone", rooms)
	}
}

// coordinatingOver is coordinating over store s.
func (w *world) coordinatingOver(ops paths.TeamID, s state.Store) *fakeTeam {
	w.t.Helper()
	return w.coordinatingUnder(ops, s, coordinatorRoster(ops))
}

// coordinatingUnder is coordinatingOver with roster r verified.
func (w *world) coordinatingUnder(ops paths.TeamID, s state.Store, r proto.Roster) *fakeTeam {
	w.t.Helper()
	f := w.sendingUnder(ops, s, r)
	f.q.mu.Lock()
	f.q.idx, f.q.self, f.q.events = proto.NewQuestionIndex(paths.ServerName(ops), 0), agent(ops, 1), map[string]json.RawMessage{}
	f.q.mu.Unlock()
	return f
}

// A digest of more parts than the hour's report allowance has left is refused 14 report-rate
// before any part is posted, naming its parts and what is left, and spends nothing.
func TestDigestTheHourCannotHoldIsRefusedBeforeAnyPart(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	now := w.clk.WallMS()
	limit := proto.DefaultLimits().ReportPerHour
	used := make([]int64, 0, limit-1)
	for i := range limit - 1 {
		used = append(used, now-(limit-i)*60_000)
	}
	f := w.coordinatingOver(ops, w.withReportTimes(ops, used...))
	waitingQuestions(t, w, f, ops, 12)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	refusedCode(t, "a digest the hour cannot hold", d.d, exits.CodeReportRate)
	// The oldest of the window's 5 reports, 6 minutes old, leaves it in 54 minutes: then 2 are left.
	msg := d.d.Error.Message
	if !strings.Contains(msg, "2 reports") || !strings.Contains(msg, "1 left") || !strings.Contains(msg, "run it again in 3240 seconds") || len(f.notices.sent()) != 0 {
		t.Errorf("the refusal = %q, sends %d", d.d.Error.Message, len(f.notices.sent()))
	}
	if s := w.store(ops); len(s.Outbox.Reports) != len(used) {
		t.Errorf("the refusal spent the window: %v", s.Outbox.Reports)
	}
}

// A digest of more parts than a team allows reports in an hour is 10 body, nothing posted.
func TestDigestPastTheHoursAllowanceIsRefusedAsBody(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 60)
	refusedCode(t, "a digest past the hour's allowance", w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil).d, exits.CodeBody)
	if len(f.notices.sent()) != 0 {
		t.Errorf("a digest past the hour's allowance posted %d parts", len(f.notices.sent()))
	}
}

// Every limit a part's Admit applies is checked before the first part (issue #450 review 1): a
// digest of more parts than the team's send_burst can ever send at once is 10 body, nothing
// posted, where part 1 used to go and part 2 be refused `rate`.
func TestDigestPastTheSendBurstIsRefusedBeforeAnyPart(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	r := coordinatorRoster(ops)
	r.Limits.SendBurst = 1
	f := w.coordinatingUnder(ops, w.newStore(ops), r)
	waitingQuestions(t, w, f, ops, 12)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	refusedCode(t, "a digest past the send burst", d.d, exits.CodeBody)
	if !strings.Contains(d.d.Error.Message, "send_burst") || len(f.notices.sent()) != 0 {
		t.Errorf("the refusal = %q, sends %d", d.d.Error.Message, len(f.notices.sent()))
	}
}

// A digest of more parts than the send bucket holds now is refused 14 rate before any part,
// naming what it holds and when it holds enough, and spends nothing.
func TestDigestTheSendRateCannotTakeIsRefusedBeforeAnyPart(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	// One token now; send_per_minute 20 refills the second in 3 s.
	s.Outbox.Gate = state.Gate{Credit: 60_000, AtMS: w.clk.WallMS(), Recent: []state.GateKey{}}
	f := w.coordinatingOver(ops, s)
	waitingQuestions(t, w, f, ops, 12)
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	refusedCode(t, "a digest the send rate cannot take", d.d, exits.CodeRate)
	msg := d.d.Error.Message
	if !strings.Contains(msg, "2 reports") || !strings.Contains(msg, "allows 1 now") || !strings.Contains(msg, "run it again in 3 seconds") || len(f.notices.sent()) != 0 {
		t.Errorf("the refusal = %q, sends %d", msg, len(f.notices.sent()))
	}
	if g := w.store(ops).Outbox.Gate; g.Credit != 60_000 || len(w.store(ops).Outbox.Reports) != 0 {
		t.Errorf("the refusal spent the budget: gate %+v", g)
	}
}

// A digest whose parts were all posted within the duplicate window is refused whole, nothing
// posted again.
func TestDigestPostedTwiceInAMinuteIsRefusedWhole(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 12)
	if d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil); d.d.Error != nil {
		t.Fatalf("the first --digest = %v", d.d.Error)
	}
	posted := len(f.notices.sent())
	refusedCode(t, "the same digest again", w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil).d, exits.CodeDuplicate)
	if len(f.notices.sent()) != posted {
		t.Errorf("the same digest again posted %d more", len(f.notices.sent())-posted)
	}
}
