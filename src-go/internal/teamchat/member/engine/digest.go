package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

const (
	msgDigestLine    exits.Template = "{}'s line in the digest is {} bytes, more than one report can hold beside the digest's headline; shorten its headline with teamchat retitle"
	msgDigestParts   exits.Template = "the digest of team {} is {} reports, more than the {} a team allows in an hour; close the questions that no longer wait, then run it again"
	msgDigestNoRoom  exits.Template = "the digest of team {} is {} reports and the hour's report allowance has {} left; nothing was posted; run it again in {} seconds"
	matrixToPrefix                  = "https://matrix.to/#/"
	digestPartSuffix                = " (%d/%d)"
	// digestEmoji is the coordinator skill's "needs you" (section 4), on every line.
	digestEmoji = "❓"
	// digestAsk is each report's last line: what the human does.
	digestAsk = "Answer each in its thread: its link opens it."
)

// digest is 2.6's --digest (Plan 00271): what waits on the humans, posted to the reports room as
// one report, or as numbered parts when one cannot hold it; nothing waiting posts nothing. Each
// part is its own report and answers its own sent record. A digest the hour's report allowance
// cannot hold whole is refused before any part is posted; a part refused after others were posted
// ends the verb with its refusal, after the sent records of those posted.
func (e *Engine) digest(ctx context.Context, flag *paths.TeamID, out RecordWriter) wire.Done {
	st, err := e.questionsTeam(ctx, flag)
	if err != nil {
		return doneOf(err)
	}
	view, err := indexView(ctx, st)
	if err != nil {
		return doneOf(err)
	}
	lines := digestLines(st, view.Index, e.cfg.Clock.WallMS())
	if len(lines) == 0 {
		return writeRecords(out)
	}
	parts, err := digestParts(st.id, lines)
	if err != nil {
		return doneOf(err)
	}
	if len(parts) > 1 {
		if err := e.digestFits(ctx, st, int64(len(parts))); err != nil {
			return doneOf(err)
		}
	}
	for _, text := range parts {
		d := e.send(ctx, st, state.SendReport, func(c proto.Composer) (proto.Outgoing, error) { return c.Report(text) }, out)
		if d.Error != nil {
			return d
		}
	}
	return wire.Done{}
}

// digestFits refuses a digest of parts reports that the sender's report window cannot take now:
// 10 body for more than a team allows in an hour at all, else 14 report-rate naming when enough
// of the window's reports have left it.
func (e *Engine) digestFits(ctx context.Context, st sendTeam, parts int64) error {
	limit := st.roster.Limits.ReportPerHour
	if parts > limit {
		return exits.New(exits.CodeBody, &st.id, msgDigestParts, exits.Team(st.id), exits.Count(parts), exits.Count(limit))
	}
	var (
		times   []int64
		missing error
	)
	if err := e.do(ctx, func() {
		h := e.teams[st.id]
		switch {
		case h == nil || h.removed:
			missing = exits.New(exits.CodeUsage, &st.id, msgNotHeld, exits.Team(st.id))
		case h.store != nil:
			times = slices.Clone(h.store.Outbox.Reports)
		}
	}); err != nil {
		return exits.New(exits.CodeTimedOut, &st.id, msgTimedOut, exits.Team(st.id))
	}
	if missing != nil {
		return missing
	}
	now := e.cfg.Clock.WallMS()
	window := proto.SeedWindow(st.self, times)
	held := window.Within(st.self, proto.ReportWindowMs, now)
	left := max(limit-int64(len(held)), 0)
	if parts <= left {
		return nil
	}
	freed := held[parts-left-1] + proto.ReportWindowMs - now
	return exits.New(exits.CodeReportRate, &st.id, msgDigestNoRoom,
		exits.Team(st.id), exits.Count(parts), exits.Count(left), exits.Count((max(freed, 0)+999)/1000))
}

// digestLine is one waiting question's line of the digest, without its newline.
type digestLine struct {
	n    int64
	text string
}

// digestLines are the digest's lines, one per question waiting on the humans, the longest
// waiting first: its name, its age, the seats it is for, its headline and the permalink to its
// thread. Nothing of the question beyond its headline is written.
func digestLines(st sendTeam, x *proto.QuestionIndex, now int64) []digestLine {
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
		if st.roster.Rooms.Questions != "" && q.EventID != "" {
			line += " <" + matrixLink(st.roster.Rooms.Questions, q.EventID, server) + ">"
		} else {
			line += " (not posted yet)"
		}
		out = append(out, digestLine{n: n, text: line})
	}
	return out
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
