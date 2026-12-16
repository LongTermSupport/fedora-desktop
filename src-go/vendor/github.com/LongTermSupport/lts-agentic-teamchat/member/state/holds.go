package state

import (
	"errors"
	"slices"
)

// MaxHolds bounds holds.json.
const MaxHolds = 1 << 11

const holdsFile = "holds.json"

// capHolds is how many holds the file keeps: a closed list, so what the link cannot tell is never
// an unbounded record.
const capHolds = 16

// The kinds of a hold: a signal or a membership notice the session was never told.
const (
	HoldSignal     = "signal"
	HoldMembership = "membership"
)

// The reasons of a hold, a closed set: why the input could not be told.
const (
	WhyUntimed = "untimed"
	WhyUntold  = "untold"
)

var (
	holdKinds = []string{HoldSignal, HoldMembership}
	holdWhys  = []string{WhyUntimed, WhyUntold}
)

// ErrHoldsFull is a hold the file has no room for: the list is closed at its cap.
var ErrHoldsFull = errors.New("state: the held list is full")

// Hold is one signal or notice the session was never told, by its identity: ID is the signal's
// own id, or for a notice a digest of the teams it names, never the text of either.
//
// Until is the wall time in milliseconds at which the hold is moot and lets go by itself (a
// signal's own end), or 0 for a hold with no end.
type Hold struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Why   string `json:"why"`
	Until int64  `json:"until,omitempty"`
}

// Holds is holds.json (Plan 00012 Task 2.7): what the link holds a seat for and cannot mend by
// trying again, kept so a restart still shows it, until the session is warned, the hold's own time
// has passed or the file is deliberately removed. Overflow says a hold was dropped for want of
// room: the list is then not the whole of what was held.
type Holds struct {
	V        int    `json:"v"`
	Held     []Hold `json:"held"`
	Overflow bool   `json:"overflow,omitempty"`
}

// Clone is h with a list of its own.
func (h Holds) Clone() Holds {
	h.Held = slices.Clone(h.Held)
	return h
}

// Keep holds x; an identity held already has its reason and end replaced. Past the cap it is
// ErrHoldsFull and the list is marked Overflow, so the drop is recorded, never silent.
func (h *Holds) Keep(x Hold) error {
	for i, y := range h.Held {
		if y.Kind == x.Kind && y.ID == x.ID {
			h.Held[i] = x
			return nil
		}
	}
	if len(h.Held) >= capHolds {
		h.Overflow = true
		return ErrHoldsFull
	}
	h.Held = append(h.Held, x)
	return nil
}

// Release lets go of the hold of kind and id, and is whether there was one.
func (h *Holds) Release(kind, id string) bool {
	before := len(h.Held)
	h.Held = slices.DeleteFunc(h.Held, func(x Hold) bool { return x.Kind == kind && x.ID == id })
	return len(h.Held) != before
}

// Encode is the file's bytes.
func (h Holds) Encode() ([]byte, error) {
	h.V = Version
	if h.Held == nil {
		h.Held = []Hold{}
	}
	return encode(holdsFile, h, DecodeHolds)
}

// DecodeHolds reads holds.json strictly.
func DecodeHolds(data []byte) (Holds, error) {
	var h Holds
	if err := decodeStrict(holdsFile, data, MaxHolds, &h, func(c *rules) { h.check(c) }); err != nil {
		return Holds{}, err
	}
	return h, nil
}

func (h Holds) check(c *rules) {
	c.need(len(h.Held) <= capHolds, "more holds than the file keeps")
	for i, x := range h.Held {
		c.need(slices.Contains(holdKinds, x.Kind), "a hold's kind is not signal or membership")
		c.need(SignalIDRule(x.ID) == "", "a hold's id is not 16 hex digits")
		c.need(slices.Contains(holdWhys, x.Why), "a hold's why is not untimed or untold")
		c.need(x.Until >= 0, "a hold's end is before the epoch")
		c.need(!slices.ContainsFunc(h.Held[:i], func(y Hold) bool { return y.Kind == x.Kind && y.ID == x.ID }), "a hold is kept twice")
	}
}
