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

// qLink is the matrix.to permalink of question event n in the questions room of team ops.
func qLink(ops paths.TeamID, n int) string {
	return "https://matrix.to/#/" + qRoom + "/" + evID(n) + "?via=" + paths.ServerName(ops)
}

// waitingQuestions folds k questions of agent 1, each waiting on the humans, the oldest first.
func waitingQuestions(t *testing.T, w *world, f *fakeTeam, ops paths.TeamID, k int) {
	t.Helper()
	now := w.clk.WallMS()
	for i := range k {
		countQuestion(t, f, ops, evID(qOwnEv+100*i), agent(ops, 1), now-int64(k-i)*60_000)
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
		"❓ Q1 (2m): Which licence for the docs? <" + qLink(ops, qOwnEv) + ">",
		"❓ Q2 (1m): Which licence for the docs? <" + qLink(ops, qOwnEv+100) + ">",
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
		if !strings.HasPrefix(l, "❓ "+proto.QuestionName(i+1)+" (") || !strings.HasSuffix(l, " <"+qLink(ops, qOwnEv+100*i)+">") {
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
	f := w.sendingUnder(ops, s, coordinatorRoster(ops))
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
	if !strings.Contains(d.d.Error.Message, "2 reports") || !strings.Contains(d.d.Error.Message, "1 left") || len(f.notices.sent()) != 0 {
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
