// Package elsewhere gives other packages records by pointer.
package elsewhere

import (
	"errors"
	"fmt"
)

// Held is an answer: only the function that makes it puts its failure in.
type Held struct {
	Out string
	Err error
}

// Hold gives an answer and its failure.
func Hold(name string) *Held { return &Held{Out: name, Err: errors.New("no")} }

// Shout reads what the answer holds and asks nothing.
func (h *Held) Shout() string { return h.Out + "!" }

// Good asks whether the answer failed.
func (h *Held) Good() bool { return h.Err == nil }

// Show reads what an answer holds and asks nothing.
func Show(title string, h *Held) string { return title + h.Out }

// ShowAsked reads an answer that did not fail.
func ShowAsked(title string, h *Held) string {
	if h.Err != nil {
		return title + h.Err.Error()
	}
	return title + h.Out
}

// Noted keeps its failure's words, not the error.
type Noted struct{ Out, Why string }

// Note gives an answer and why there is none.
func Note(name string) Noted {
	n := Noted{Out: name}
	if err := errors.New("no"); name == "" {
		n.Why = err.Error()
	}
	return n
}

// Printer is no answer: it notes its own failure as it goes.
type Printer struct {
	Lines int
	Err   error
}

// Print writes s, and notes a failure to.
func (p *Printer) Print(s string) {
	if _, err := fmt.Println(s); err != nil {
		p.Err = err
	}
	p.Lines++
}
