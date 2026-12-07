package state

import (
	"strings"
	"testing"
)

const workGood = `{"v":1,"next":3,"rows":[` +
	`{"id":"W1","what":"land the ledger","owner":"repo.2+desk.podman","waits_on":"CI","next_check_ms":1760000900000,"links":["https://example.com/pr/1"],"status":"waiting","opened_ms":1760000000000,"updated_ms":1760000100000},` +
	`{"id":"W2","what":"ask about the licence","owner":null,"waits_on":null,"next_check_ms":null,"links":[],"status":"open","opened_ms":1760000000000,"updated_ms":1760000000000}]}`

// Issue 74: work.json, a seat's work ledger, is read strictly: each open row's id, text, owner,
// wait, next check, links and status, and the number the next row takes.
func TestWorkDecodes(t *testing.T) {
	w, err := DecodeWork([]byte(workGood))
	check(t, err)
	if w.Next != 3 || len(w.Rows) != 2 || w.Rows[0].ID != "W1" || *w.Rows[0].WaitsOn != "CI" || w.Rows[1].Owner != nil || len(w.Rows[1].Links) != 0 {
		t.Fatalf("DecodeWork = %+v", w)
	}
	strictRefusals(t, workFile, workGood, "next", MaxWork, DecodeWork)
	refusesAll(t, workFile, workGood, DecodeWork, []refusal{
		{`"next":3`, `"next":0`, CodeSchema},
		{`"next":3`, `"next":2`, CodeSchema},
		{`"id":"W2"`, `"id":"W1"`, CodeSchema},
		{`"id":"W2"`, `"id":"W02"`, CodeSchema},
		{`"id":"W2"`, `"id":"SECRET"`, CodeSchema},
		{`"what":"ask about the licence"`, `"what":""`, CodeSchema},
		{`"what":"ask about the licence"`, `"what":"SECRET\nline"`, CodeSchema},
		{`"what":"ask about the licence"`, `"what":"` + strings.Repeat("x", MaxWorkWhat+1) + `"`, CodeSchema},
		{`"owner":null`, `"owner":""`, CodeSchema},
		{`"waits_on":null`, `"waits_on":"` + strings.Repeat("x", MaxWorkWaitsOn+1) + `"`, CodeSchema},
		{`"next_check_ms":null`, `"next_check_ms":0`, CodeSchema},
		{`"links":[]`, `"links":null`, CodeSchema},
		{`"links":[]`, `"links":[""]`, CodeSchema},
		{`"links":[]`, `"links":["a","b","c","d","e"]`, CodeSchema},
		{`"status":"open"`, `"status":"done"`, CodeSchema},
		{`"status":"open"`, `"status":"SECRET"`, CodeSchema},
		{`"opened_ms":1760000000000,"updated_ms":1760000000000}]`, `"opened_ms":0,"updated_ms":1760000000000}]`, CodeSchema},
		{`"opened_ms":1760000000000,"updated_ms":1760000000000}]`, `"opened_ms":1760000000000,"updated_ms":1}]`, CodeSchema},
		{`"rows":[`, `"rows":null,"x":[`, CodeSchema},
	})
	accepts(t, DecodeWork, `{"v":1,"next":1,"rows":[]}`)
}

// Issue 74: the ledger goes through state.Write and Read, and a nil links list is written as [].
func TestWorkRoundTrips(t *testing.T) {
	w, err := DecodeWork([]byte(workGood))
	check(t, err)
	roundTrips(t, w, MaxWork, DecodeWork)
	w.Rows[1].Links = nil
	data, err := w.Encode()
	check(t, err)
	if !strings.Contains(string(data), `"links":[]`) {
		t.Fatalf("a nil links list encoded as %s", data)
	}
	if _, err := (Work{Next: 1}).Encode(); err != nil {
		t.Fatalf("an empty ledger did not encode: %v", err)
	}
}

// Issue 74: a ledger of the most rows, each at every cap and written in its longest escaped
// form, fits its file cap; one row more is refused.
func TestTheLargestWorkFits(t *testing.T) {
	long := func(n int) string { return strings.Repeat("<", n) }
	owner, waits, check1 := long(MaxWorkOwner), long(MaxWorkWaitsOn), int64(1)
	w := Work{Next: MaxWorkRows + 1}
	for i := range MaxWorkRows {
		links := make([]string, MaxWorkLinks)
		for j := range links {
			links[j] = long(MaxWorkLink)
		}
		w.Rows = append(w.Rows, WorkRow{
			ID: WorkID(int64(i + 1)), What: long(MaxWorkWhat), Owner: &owner, WaitsOn: &waits, NextCheckMS: &check1,
			Links: links, Status: WorkWaiting, OpenedMS: 1, UpdatedMS: 1,
		})
	}
	data, err := w.Encode()
	check(t, err)
	if len(data) > MaxWork {
		t.Fatalf("the largest ledger is %d bytes, over its cap of %d", len(data), MaxWork)
	}
	w.Next++
	w.Rows = append(w.Rows, WorkRow{ID: WorkID(MaxWorkRows + 1), What: "x", Links: []string{}, Status: WorkOpen, OpenedMS: 1, UpdatedMS: 1})
	if _, err := w.Encode(); err == nil {
		t.Fatal("a ledger over its row cap encoded")
	}
}

// Issue 74: a row id is W and its number, and only that reads back.
func TestWorkIDs(t *testing.T) {
	for _, c := range []struct {
		id string
		n  int64
		ok bool
	}{{"W1", 1, true}, {"W42", 42, true}, {"W0", 0, false}, {"W01", 0, false}, {"w1", 0, false}, {"W", 0, false}, {"W-1", 0, false}, {"W99999999999999999999", 0, false}} {
		n, ok := ParseWorkID(c.id)
		if n != c.n || ok != c.ok {
			t.Errorf("ParseWorkID(%q) = %d %v", c.id, n, ok)
		}
		if ok && WorkID(n) != c.id {
			t.Errorf("WorkID(%d) = %s", n, WorkID(n))
		}
	}
}
