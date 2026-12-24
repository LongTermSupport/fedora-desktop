package proto

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// ReportFact is one report as the liaison read it from the reports room: who posted it, its text
// and the event's own origin_server_ts.
type ReportFact struct {
	Sender string
	Body   string
	Ms     int64
}

// SummaryQuestion is an open question in a summary: its number, headline, how long it has been
// asked in whole seconds (0 for an ask stamped after now) and whether a human is awaited on it.
type SummaryQuestion struct {
	N        int64
	Headline string
	AgeS     int64
	Waiting  bool
}

// Summary is the skeleton of a progress update (Plan 00004 Task 3.1): the facts, with no wording of
// the liaison's own. Open is by question number; Reports is newest first.
type Summary struct {
	Open     []SummaryQuestion
	Answered int
	Closed   int
	Reports  []ReportFact
	// QuestionsUnknown is set by a caller that could not read the thread index: Text then says the
	// open questions are not known, in place of the none-open line and the counts.
	QuestionsUnknown bool
}

// BuildSummary folds the thread index's questions and the reports read into a Summary at nowMs. It
// is pure: it reads no clock and leaves its inputs as they were.
func BuildSummary(questions []IndexedQuestion, reports []ReportFact, nowMs int64) Summary {
	var s Summary
	for _, q := range questions {
		switch q.State() {
		case QuestionClosed:
			s.Closed++
		case QuestionAnswered:
			s.Answered++
		default:
			s.Open = append(s.Open, SummaryQuestion{N: q.N, Headline: q.Headline, AgeS: max(0, (nowMs-q.AskedMs)/1000), Waiting: q.Waiting()})
		}
	}
	slices.SortFunc(s.Open, func(a, b SummaryQuestion) int { return cmp.Compare(a.N, b.N) })
	s.Reports = slices.Clone(reports)
	slices.SortStableFunc(s.Reports, compareReports)
	return s
}

// compareReports orders newest first, then by sender and body so equal instants sort alike.
func compareReports(a, b ReportFact) int {
	return cmp.Or(cmp.Compare(b.Ms, a.Ms), cmp.Compare(a.Sender, b.Sender), cmp.Compare(a.Body, b.Body))
}

// Questions is every counted question, by number, with the coordinator's own placed ones.
func (x *QuestionIndex) Questions() []IndexedQuestion {
	var out []IndexedQuestion
	for _, n := range x.numbers() {
		if q, ok := x.Question(n); ok {
			out = append(out, q)
		}
	}
	return out
}

// writeQuestions writes the open questions and the counts of the others, or the line that says the
// questions are not known.
func (s Summary) writeQuestions(b *strings.Builder) {
	if s.QuestionsUnknown {
		b.WriteString("the open questions are not known: the questions room is not read yet\n")
		return
	}
	if len(s.Open) == 0 {
		b.WriteString("no question is open\n")
	}
	for _, q := range s.Open {
		b.WriteString("Q" + strconv.FormatInt(q.N, 10) + " " + q.Headline + ", asked " + strconv.FormatInt(q.AgeS, 10) + " s ago")
		if q.Waiting {
			b.WriteString(", waiting on a human")
		}
		b.WriteString("\n")
	}
	b.WriteString(strconv.Itoa(s.Answered) + " answered, " + strconv.Itoa(s.Closed) + " closed\n")
}

// Text is the skeleton as plain lines. A part with nothing in it says so, so an empty summary is
// never read as a full one.
func (s Summary) Text() string {
	var b strings.Builder
	s.writeQuestions(&b)
	if len(s.Reports) == 0 {
		b.WriteString("no report is known\n")
	}
	for _, r := range s.Reports {
		b.WriteString(r.Sender + ": " + r.Body + "\n")
	}
	return b.String()
}
