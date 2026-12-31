// Package failures is the failed delivery record (Plan 00018, issue 131): what a member writes
// when a send of its reaches a bounce or goes unanswered past the team's receipt warning, and
// what `teamchat failures` reads back from every member store of a host. It is the one reader
// and writer of a seat's failures file; no other package opens it (the failuresfile detector).
//
// A record names the addressee seat, the reason and the time, and never any text a sender wrote.
// A seat's directory can be mounted read-write into a container, so a reader trusts no line: each
// is validated, a bad one is dropped and named, and the file's size and record count are bounded.
package failures

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The record's constants.
const (
	// Version is the one record version; keys are only ever added within it.
	Version = 1
	// MaxRecords bounds a store's records to the newest.
	MaxRecords = 256
	// MaxLine bounds one record's line; a real one is under 400 bytes.
	MaxLine = 1024
	// MaxFile bounds the failures file a reader takes: 256 lines of MaxLine, rounded up.
	MaxFile = 512 << 10
	// MaxFutureMS is how far past now a record's time may be before a reader names it: two
	// minutes, for the host and the member share one clock. Such a record is kept, read as now
	// (Clamp), never dropped: a clock that stepped back makes honest records read as future.
	MaxFutureMS = 2 * 60 * 1000
	// MaxNamed bounds the problems a collection names one by one; the rest are counted.
	MaxNamed = 20

	ReasonBounced   = "bounced"
	ReasonNoReceipt = "no-receipt"
)

// Record is one failed delivery: Item is the send's event ID, Seat the addressee's full seat ID
// (its handle, never a nickname), AtMS the time the record was written, never earlier than the
// record before it in its store.
type Record struct {
	V      int    `json:"v"`
	Team   string `json:"team"`
	Seat   string `json:"seat"`
	Reason string `json:"reason"`
	AtMS   int64  `json:"at_ms"`
	Item   string `json:"item"`
	// Clamped is set by a reader on a record whose time was more than MaxFutureMS ahead and was
	// read as now; it is never written.
	Clamped bool `json:"-"`
}

// Clamp is r with a time ahead of nowMS read as nowMS, so what a consumer reads never passes now
// and its high-water mark cannot be pushed past every real failure. A time more than MaxFutureMS
// ahead also sets Clamped, for the reader to name.
func Clamp(r Record, nowMS int64) Record {
	if r.AtMS > nowMS+MaxFutureMS {
		r.Clamped = true
	}
	if r.AtMS > nowMS {
		r.AtMS = nowMS
	}
	return r
}

// Encode writes rs to w, one JSON object per line.
func Encode(w io.Writer, rs []Record) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, r := range rs {
		if err := enc.Encode(r); err != nil {
			return fmt.Errorf("failures: encode a record: %w", err)
		}
	}
	return nil
}

// Validate is whether r is a record of team's, as a reader at nowMS may trust it.
func Validate(r Record, team paths.TeamID) error {
	h, agent := proto.ParseHandle(r.Seat)
	switch {
	case r.V != Version:
		return fmt.Errorf("version %d is not %d", r.V, Version)
	case r.Team != team.String():
		return fmt.Errorf("the record is of team %q, not %q", clip(r.Team), team)
	case !agent || h.String() != r.Seat:
		return fmt.Errorf("seat %q is not a seat ID", clip(r.Seat))
	case r.Reason != ReasonBounced && r.Reason != ReasonNoReceipt:
		return fmt.Errorf("reason %q is not bounced or no-receipt", clip(r.Reason))
	case r.AtMS <= 0:
		return fmt.Errorf("at_ms %d is not a time", r.AtMS)
	case !proto.ValidEventID(r.Item):
		return fmt.Errorf("item %q is not an event ID", clip(r.Item))
	}
	return nil
}

// clip bounds a value quoted back from an untrusted file.
func clip(s string) string {
	s = strings.ToValidUTF8(s, "?")
	if len(s) <= 40 {
		return s
	}
	n := 40
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}

// Add appends r to one store's list unless its item and seat are there already, which are never
// rewritten; r's time is raised to the last record's so the list stays in time order, and the
// list is bounded to the newest MaxRecords. It is whether r was added.
func Add(list []Record, r Record) ([]Record, bool) {
	if slices.ContainsFunc(list, func(x Record) bool { return x.Item == r.Item && x.Seat == r.Seat }) {
		return list, false
	}
	if n := len(list); n > 0 && r.AtMS < list[n-1].AtMS {
		r.AtMS = list[n-1].AtMS
	}
	list = append(list, r)
	if over := len(list) - MaxRecords; over > 0 {
		list = slices.Clone(list[over:])
	}
	return list, true
}

// Since is the records newer than ms, in order.
func Since(list []Record, ms int64) []Record {
	var out []Record
	for _, r := range list {
		if r.AtMS > ms {
			out = append(out, r)
		}
	}
	return out
}

// Merge is the lists as one, a record once per team, item and seat (the earliest), oldest first.
func Merge(lists ...[]Record) []Record {
	type key struct{ team, item, seat string }
	first := map[key]Record{}
	for _, l := range lists {
		for _, r := range l {
			k := key{r.Team, r.Item, r.Seat}
			if have, ok := first[k]; !ok || r.AtMS < have.AtMS {
				first[k] = r
			}
		}
	}
	out := make([]Record, 0, len(first))
	for _, r := range first {
		out = append(out, r)
	}
	slices.SortFunc(out, cmpRecords)
	return out
}

func cmpRecords(a, b Record) int {
	switch {
	case a.AtMS != b.AtMS:
		if a.AtMS < b.AtMS {
			return -1
		}
		return 1
	case a.Team != b.Team:
		return strings.Compare(a.Team, b.Team)
	case a.Seat != b.Seat:
		return strings.Compare(a.Seat, b.Seat)
	}
	return strings.Compare(a.Item, b.Item)
}
