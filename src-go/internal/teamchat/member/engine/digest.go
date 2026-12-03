package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

const (
	msgDigestLine   exits.Template = "{}'s line in the digest is {} bytes, more than one report can hold beside the digest's headline; shorten its headline with teamchat retitle"
	msgDigestParts  exits.Template = "the digest of team {} is {} reports, more than the {} a team allows in an hour; close the questions that no longer wait, then run it again"
	msgDigestNoRoom exits.Template = "the digest of team {} is {} reports and the hour's report allowance has {} left; nothing was posted; run it again in {} seconds"
	msgDigestBurst  exits.Template = "the digest of team {} is {} reports, more than the {} sends the team's send_burst allows at once; close the questions that no longer wait, then run it again"
	msgDigestNoRate exits.Template = "the digest of team {} is {} reports and the send rate allows {} now; nothing was posted; run it again in {} seconds"
	matrixToPrefix                 = "https://matrix.to/#/"
	// digestLinkText names each line's link, so the line shows words, not ids (the coordinator
	// skill's shape).
	digestLinkText   = "open thread"
	digestPartSuffix = " (%d/%d)"
	// digestEmoji is the coordinator skill's "needs you" (section 4), on every line.
	digestEmoji = "❓"
	// digestAsk is each report's last line: what the human does.
	digestAsk = "Answer each in its thread: its link opens it."
)

// digest is 2.6's --digest (Plan 00271): what waits on the humans, posted to the reports room as
// one report, or as numbered parts when one cannot hold it; nothing waiting posts nothing. Each
// part is its own report and answers its own sent record. A digest some part of which a limit
// would refuse is refused before any part is posted (admitsAll); a part refused after others were
// posted (a send between the check and it) ends the verb with its refusal, after the sent
// records of those posted.
func (e *Engine) digest(ctx context.Context, flag *paths.TeamID, out RecordWriter) wire.Done {
	st, err := e.questionsTeam(ctx, flag)
	if err != nil {
		return doneOf(err)
	}
	view, err := indexView(ctx, st)
	if err != nil {
		return doneOf(err)
	}
	openers, d := e.openEmptyThreads(ctx, st, view.Index, out)
	if d.Error != nil {
		return d
	}
	lines := digestLines(st, view.Index, openers, e.cfg.Clock.WallMS())
	if len(lines) == 0 {
		return writeRecords(out)
	}
	parts, err := digestParts(st.id, lines)
	if err != nil {
		return doneOf(err)
	}
	compose := func(text string) composeFunc {
		return func(c proto.Composer) (proto.Outgoing, error) { return c.Report(text) }
	}
	if len(parts) > 1 {
		if d := e.digestFits(ctx, st, parts, compose); d.Error != nil {
			return d
		}
	}
	for _, text := range parts {
		d := e.send(ctx, st, state.SendReport, compose(text), out)
		if d.Error != nil {
			return d
		}
	}
	return wire.Done{}
}

// digestFits refuses, before any part is posted, a digest of parts that a limit would refuse in
// part: 10 body for more parts than a team allows reports in an hour or sends at once at all;
// else each part composed and every part's admission checked whole (admitsAll), a refusal
// answered for the whole digest: 14 report-rate or 14 rate naming when enough budget is back,
// any other (a part posted within the duplicate window) as the send's own refusal.
func (e *Engine) digestFits(ctx context.Context, st sendTeam, parts []string, compose func(string) composeFunc) wire.Done {
	n, l := int64(len(parts)), st.roster.Limits
	switch {
	case n > l.ReportPerHour:
		return doneOf(exits.New(exits.CodeBody, &st.id, msgDigestParts, exits.Team(st.id), exits.Count(n), exits.Count(l.ReportPerHour)))
	case n > l.SendBurst:
		return doneOf(digestPastBurst(st, n))
	}
	ending := func() wire.Done { return doneOf(exits.New(exits.CodeTimedOut, &st.id, msgTimedOut, exits.Team(st.id))) }
	sends := make([]composedSend, 0, len(parts))
	for _, text := range parts {
		cs, d, ok := e.composeSend(ctx, st, state.SendReport, compose(text), ending)
		if !ok {
			return d
		}
		sends = append(sends, cs)
	}
	check, err := e.admitsAll(ctx, st, sends)
	if err != nil {
		return doneOf(err)
	}
	if check.part < 0 {
		return wire.Done{}
	}
	return doneOf(digestRefusal(st, n, check, e.cfg.Clock.WallMS()))
}

// digestPastBurst is the refusal of a digest of more parts than the team's send_burst: its
// bucket never holds them all, so no wait would let it post whole.
func digestPastBurst(st sendTeam, n int64) error {
	return exits.New(exits.CodeBody, &st.id, msgDigestBurst, exits.Team(st.id), exits.Count(n), exits.Count(st.roster.Limits.SendBurst))
}

// digestRefusal is a whole check's refusal as the digest's exit, figured from the store as the
// check found it: the report window's or the bucket's naming how much is left and when enough
// is back, any other as the send's own refusal.
func digestRefusal(st sendTeam, n int64, check wholeCheck, now int64) error {
	re, ok := errors.AsType[*proto.RefusalError](check.refusal)
	if !ok || re.Reason != proto.ReasonRate {
		return refusal(st.id, check.refusal)
	}
	l := st.roster.Limits
	if re.Detail == proto.DetailReportPerHour {
		window := proto.SeedWindow(st.self, check.before.Outbox.Reports)
		held := window.Within(st.self, proto.ReportWindowMs, now)
		left := max(l.ReportPerHour-int64(len(held)), 0)
		freed := held[min(n-left-1, int64(len(held))-1)] + proto.ReportWindowMs - now
		return exits.New(exits.CodeReportRate, &st.id, msgDigestNoRoom,
			exits.Team(st.id), exits.Count(n), exits.Count(left), exits.Count((max(freed, 0)+999)/1000))
	}
	g := check.before.Outbox.Gate
	b := proto.Bucket{Credit: g.Credit, AtMs: g.AtMS}
	wait, reachable := b.Until(l, n, now)
	if !reachable {
		return digestPastBurst(st, n)
	}
	return exits.New(exits.CodeRate, &st.id, msgDigestNoRate,
		exits.Team(st.id), exits.Count(n), exits.Count(b.Held(l, now)), exits.Count((wait+999)/1000))
}

// openEmptyThreads posts, before the digest, the opener of each waiting question whose thread
// holds no post yet (one asked before ask-human posted openers, or whose opener was refused), so
// that every line links to a post inside its thread (issue #506). Each opener answers its own
// sent record. It gives each opened question's opener id, nil for one queued.
func (e *Engine) openEmptyThreads(ctx context.Context, st sendTeam, x *proto.QuestionIndex, out RecordWriter) (map[int64]*string, wire.Done) {
	openers := map[int64]*string{}
	if st.roster.Rooms.Questions == "" {
		return openers, wire.Done{}
	}
	for _, n := range waitingNumbers(x) {
		q, ok := x.Question(n)
		if !ok || q.EventID == "" || threadTarget(q) != q.EventID {
			continue
		}
		s, _, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
			return c.Thread(proto.ThreadPost{N: n, Text: openerText(n), Note: true})
		})
		if err != nil {
			return nil, doneOf(err)
		}
		if err := out.Record(sentRecord(st.id, s)); err != nil {
			return nil, internal(err)
		}
		openers[n] = s.id
	}
	return openers, wire.Done{}
}

// digestLine is one waiting question's line of the digest, without its newline.
type digestLine struct {
	n    int64
	text string
}

// digestLines are the digest's lines, one per question waiting on the humans, the longest
// waiting first: its name, its age, the seats it is for, its headline and the permalink to a
// post inside its thread: the opener just posted (openers), else the thread's latest post. A
// question whose thread holds no post (its opener queued) has no link: a link to its root would
// show the message, not open the thread. Nothing of the question beyond its headline is written.
func digestLines(st sendTeam, x *proto.QuestionIndex, openers map[int64]*string, now int64) []digestLine {
	server := paths.ServerName(st.id)
	var out []digestLine
	for _, n := range waitingNumbers(x) {
		q, ok := x.Question(n)
		if !ok {
			continue
		}
		line := digestEmoji + " " + proto.QuestionName(int(n)) + " (" + age(now-q.WaitingMs)
		if len(q.AskedBy) > 0 {
			line += ", for " + strings.Join(names(st.namer(), q.AskedBy, nil), ", ")
		}
		line += "): " + q.Headline
		target := threadTarget(q)
		if opener, opened := openers[n]; opened {
			target = ""
			if opener != nil {
				target = *opener
			}
		}
		switch {
		case st.roster.Rooms.Questions == "" || q.EventID == "":
			line += " (not posted yet)"
		case target == q.EventID || target == "":
			line += " (its thread opens shortly; run the digest again)"
		default:
			line += " [" + digestLinkText + "](<" + matrixLink(st.roster.Rooms.Questions, target, server) + ">)"
		}
		out = append(out, digestLine{n: n, text: line})
	}
	return out
}

// threadTarget is the latest post in q's thread, else (an empty thread) its root. Lightning
// opens the thread view only for a link to a post inside a thread; a link to the root scrolls to
// the message (issue #506), so the digest never links a root (openEmptyThreads, digestLines).
func threadTarget(q proto.IndexedQuestion) string {
	if q.Latest != "" {
		return q.Latest
	}
	return q.EventID
}

// digestHead is the digest's headline over k waiting questions, bold, with part (a part's
// number, or "") inside it.
func digestHead(k int, part string) string {
	noun := "questions"
	if k == 1 {
		noun = "question"
	}
	return fmt.Sprintf("**Waiting on you: %d %s%s**", k, noun, part)
}

// digestReport is one report of the digest: the headline, the lines, and what the human does.
func digestReport(head string, lines []string) string {
	return head + "\n" + strings.Join(lines, "\n") + "\n" + digestAsk
}

// digestParts are the digest's reports: one when the headline, every line and the closing line
// fit a report's body, else numbered parts ("1/N" in the headline), each filled with whole lines
// in order to the limit. A line no part can hold is refused, 10 body naming its question: a line
// is never cut and a question never dropped.
func digestParts(t paths.TeamID, lines []digestLine) ([]string, error) {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, l.text)
	}
	if whole := digestReport(digestHead(len(lines), ""), texts); len(whole) <= proto.MaxReportBody {
		return []string{whole}, nil
	}
	widest := digestHead(len(lines), fmt.Sprintf(digestPartSuffix, len(lines), len(lines)))
	room := proto.MaxReportBody - len(widest) - len("\n"+digestAsk)
	var (
		groups [][]string
		size   int
	)
	for _, l := range lines {
		need := 1 + len(l.text)
		if need > room {
			return nil, exits.New(exits.CodeBody, &t, msgDigestLine,
				exits.Name(proto.QuestionName(int(l.n))), exits.Count(int64(len(l.text))))
		}
		if len(groups) == 0 || size+need > room {
			groups, size = append(groups, nil), 0
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], l.text)
		size += need
	}
	parts := make([]string, 0, len(groups))
	for i, g := range groups {
		parts = append(parts, digestReport(digestHead(len(lines), fmt.Sprintf(digestPartSuffix, i+1, len(groups))), g))
	}
	return parts, nil
}

// matrixLink is the matrix.to permalink of event in room, with server as via: each id written
// as a URI fragment's path segment (RFC 3986 pchar), so a character the segment cannot hold is
// percent-encoded and the rest stay as Matrix writes them.
func matrixLink(room, event, server string) string {
	return matrixToPrefix + fragmentSegment(room) + "/" + fragmentSegment(event) + "?via=" + fragmentSegment(server)
}

// fragmentSegment percent-encodes every byte of s that RFC 3986's pchar does not allow.
func fragmentSegment(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if pchar(c) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// pchar is RFC 3986's pchar for one byte: unreserved, a sub-delim, ':' or '@'.
func pchar(c byte) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		return true
	}
	return strings.IndexByte("-._~!$&'()*+,;=:@", c) >= 0
}

// age is a duration in ms as the digest writes it: minutes, hours, then days.
func age(ms int64) string {
	switch m := ms / 60_000; {
	case m < 60:
		return fmt.Sprintf("%dm", max(m, 0))
	case m < 48*60:
		return fmt.Sprintf("%dh", m/60)
	default:
		return fmt.Sprintf("%dd", m/(24*60))
	}
}
