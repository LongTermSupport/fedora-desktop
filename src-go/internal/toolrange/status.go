package toolrange

import (
	"maps"
	"slices"
	"strings"
)

// Report is one tool's line of `status`. Red is a host that needs somebody.
type Report struct {
	Tool, Text string
	Red        bool
}

// Status judges the lock against the ranges, with no network: every tool of rows in order, then
// any the lock has beside them.
func Status(rows []Row, l Lock, v Verifier) ([]Report, error) {
	var out []Report
	rest := maps.Clone(l)
	for _, row := range rows {
		delete(rest, row.Tool)
		r, err := report(row, l[row.Tool], v)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	for _, tool := range slices.Sorted(maps.Keys(rest)) {
		out = append(out, Report{Tool: tool, Red: true, Text: "is in the lock and has no range"})
	}
	return out, nil
}

func report(row Row, s State, v Verifier) (Report, error) {
	var wrong, notes []string
	if s.Pending != nil {
		wrong = append(wrong, "a change to "+s.Pending.Version.String()+" was not finished")
	}
	text := "nothing is installed"
	if s.Confirmed == nil {
		return Report{Tool: row.Tool, Red: true, Text: strings.Join(append([]string{text}, wrong...), "; ")}, nil
	}
	c := *s.Confirmed
	text = c.Version.String() + ", signed by " + c.KeyID
	if c.KeyID == LegacyPin {
		text = c.Version.String() + ", from the pin (" + LegacyPin + ")"
	}
	more, err := faults(row, c, v)
	if err != nil {
		return Report{}, err
	}
	wrong = append(wrong, more...)
	if s.Previous != nil {
		notes = append(notes, "before it: "+s.Previous.Version.String())
	}
	for _, h := range s.Held {
		notes = append(notes, "holds back "+h.String())
	}
	return Report{Tool: row.Tool, Red: len(wrong) > 0, Text: strings.Join(slices.Concat([]string{text}, wrong, notes), "; ")}, nil
}

// faults is why row does not allow e; none is allowed. An entry made from the pin has no key.
func faults(row Row, e Entry, v Verifier) ([]string, error) {
	var wrong []string
	if e.KeyID != LegacyPin {
		ok, err := listed(row, e.KeyID, v)
		if err != nil {
			return nil, err
		}
		if !ok {
			wrong = append(wrong, "its key is no longer listed")
		}
	}
	switch {
	case e.Version.Compare(row.Range.Low) < 0:
		wrong = append(wrong, "below the range "+row.Range.String())
	case !row.Range.Holds(e.Version):
		wrong = append(wrong, "above the range "+row.Range.String())
	case row.excepts(e.Version):
		wrong = append(wrong, "on the except list")
	}
	return wrong, nil
}

func listed(row Row, id string, v Verifier) (bool, error) {
	for _, key := range row.ReleaseKeys {
		got, err := v.ID(key)
		if err != nil {
			return false, err
		}
		if got == id {
			return true, nil
		}
	}
	return false, nil
}
