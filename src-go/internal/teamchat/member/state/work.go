package state

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The work ledger's caps (issue 74): its rows, and each text a row holds, in bytes.
const (
	MaxWorkRows    = 100
	MaxWorkWhat    = 300
	MaxWorkOwner   = 100
	MaxWorkWaitsOn = 200
	MaxWorkLink    = 300
	MaxWorkLinks   = 4
	// MaxWork bounds work.json: the most rows at every cap, each text in its longest escaped
	// form, fit (TestTheLargestWorkFits).
	MaxWork = 1<<20 + 128<<10
)

const workFile = "work.json"

// The statuses of an open row; a row that is done leaves the ledger.
const (
	WorkOpen    = "open"
	WorkWaiting = "waiting"
	WorkBlocked = "blocked"
)

// WorkStatuses are an open row's statuses.
var WorkStatuses = []string{WorkOpen, WorkWaiting, WorkBlocked}

// Work is a seat's work ledger (issue 74), <seat dir>/work.json: one row per item the session
// keeps open, written only by `teamchat work` under the seat's work.lock and read by the link
// at every SessionStart, so the open items outlive a compaction, a restart and a restore of the
// session. Next is the number the next row's id takes, so an id is never reused.
type Work struct {
	V    int       `json:"v"`
	Next int64     `json:"next"`
	Rows []WorkRow `json:"rows"`
}

// WorkRow is one open item: what it is, the seat that owns it, what it waits on (a seat, CI,
// a human, a date: free text), when it is next checked, its links and its status.
type WorkRow struct {
	ID          string   `json:"id"`
	What        string   `json:"what"`
	Owner       *string  `json:"owner"`
	WaitsOn     *string  `json:"waits_on"`
	NextCheckMS *int64   `json:"next_check_ms"`
	Links       []string `json:"links"`
	Status      string   `json:"status"`
	OpenedMS    int64    `json:"opened_ms"`
	UpdatedMS   int64    `json:"updated_ms"`
}

const workIDPrefix = "W"

// WorkID is row number n's id, W<n>.
func WorkID(n int64) string { return workIDPrefix + strconv.FormatInt(n, 10) }

// ParseWorkID is the number of a row id, W and a decimal above 0 with no leading zero.
func ParseWorkID(s string) (int64, bool) {
	digits, ok := strings.CutPrefix(s, workIDPrefix)
	if !ok || digits == "" || digits[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != digits {
		return 0, false
	}
	return n, true
}

// ValidWorkText is a row's text: one non-empty line of UTF-8 with no control character, at
// most limit bytes, so a row is one line wherever it is shown.
func ValidWorkText(s string, limit int) bool {
	return s != "" && len(s) <= limit && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Encode is the file's bytes; a nil links list is written as [].
func (w Work) Encode() ([]byte, error) {
	w.V = Version
	w.Rows = slices.Clone(w.Rows)
	if w.Rows == nil {
		w.Rows = []WorkRow{}
	}
	for i := range w.Rows {
		if w.Rows[i].Links == nil {
			w.Rows[i].Links = []string{}
		}
	}
	return encode(workFile, w, DecodeWork)
}

// DecodeWork reads work.json strictly.
func DecodeWork(data []byte) (Work, error) {
	var w Work
	if err := decodeStrict(workFile, data, MaxWork, &w, func(c *rules) { w.check(c) }); err != nil {
		return Work{}, err
	}
	return w, nil
}

func (w Work) check(c *rules) {
	c.need(w.Next >= 1, "next is not a row number")
	c.need(w.Rows != nil, "rows is not a list")
	c.need(len(w.Rows) <= MaxWorkRows, "more rows than its cap of "+strconv.Itoa(MaxWorkRows))
	seen := map[int64]bool{}
	for _, r := range w.Rows {
		n, ok := ParseWorkID(r.ID)
		c.need(ok && n < w.Next, "a row id is not W and a number below next")
		c.need(!seen[n], "a row id is repeated")
		seen[n] = true
		r.check(c)
	}
}

func (r WorkRow) check(c *rules) {
	c.need(ValidWorkText(r.What, MaxWorkWhat), "a row's what is not one line within its cap")
	c.need(r.Owner == nil || ValidWorkText(*r.Owner, MaxWorkOwner), "a row's owner is not one line within its cap")
	c.need(r.WaitsOn == nil || ValidWorkText(*r.WaitsOn, MaxWorkWaitsOn), "a row's waits_on is not one line within its cap")
	c.need(r.NextCheckMS == nil || *r.NextCheckMS > 0, "a row's next_check_ms is not a time")
	c.need(r.Links != nil && len(r.Links) <= MaxWorkLinks, "a row's links is not a list within its cap")
	for _, l := range r.Links {
		c.need(ValidWorkText(l, MaxWorkLink), "a row's link is not one line within its cap")
	}
	c.need(slices.Contains(WorkStatuses, r.Status), "a row's status is not open, waiting or blocked")
	c.need(r.OpenedMS > 0 && r.UpdatedMS >= r.OpenedMS, "a row's times are not opened then updated")
}
