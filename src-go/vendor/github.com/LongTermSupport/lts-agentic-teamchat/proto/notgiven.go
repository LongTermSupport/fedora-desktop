package proto

import (
	"slices"
	"strconv"
)

// NotGiven is a `not given:` line: the message ID from From, which this session answers for
// (Judge.Bounce), was not delivered, for Reason (one of BounceReasons). Nothing of the message
// is here.
type NotGiven struct{ ID, From, Reason string }

// Renders is whether the fact's slots all pass their grammar, so it can be shown.
func (n NotGiven) Renders() bool {
	_, ok := n.line("t")
	return ok
}

// line is the fact's line, or false when a slot fails its grammar.
func (n NotGiven) line(team string) (string, bool) {
	if !ValidEventID(n.ID) || !validSender(n.From) || !slices.Contains(BounceReasons, n.Reason) {
		return "", false
	}
	return "not given: '" + n.ID + "' from " + n.From + " was not delivered (" + n.Reason +
		"); see teamchat dropped --team " + team, true
}

// notGivenLines are the `not given:` lines, at most shown and then one line for the rest.
func (d Delivery) notGivenLines(shown int) ([]string, error) {
	var out []string
	for i, n := range d.NotGiven {
		line, ok := n.line(d.Team)
		if !ok {
			return nil, &SlotError{Slot: "not given"}
		}
		if i < shown {
			out = append(out, line)
		}
	}
	if rest := len(d.NotGiven) - shown; rest > 0 {
		out = append(out, "not given: "+strconv.Itoa(rest)+" more; see teamchat dropped --team "+d.Team)
	}
	return out, nil
}
