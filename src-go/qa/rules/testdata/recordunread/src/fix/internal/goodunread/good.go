// Package goodunread asks a record whether it failed, or hands it to code that can.
package goodunread

import (
	"errors"
	"fmt"

	"fix/internal/elsewhere"
)

type answer struct {
	name, out string
	gone      string
}

func (a answer) ok() bool { return a.gone == "" }

// text is what was printed, "" when the command did not end by itself.
func (a answer) text() string {
	if !a.ok() {
		return ""
	}
	return a.out
}

func probe(name string) answer {
	out, err := run(name)
	a := answer{name: name, out: out}
	if err != nil {
		a.gone = fmt.Sprintf("%s did not run: %v", name, err)
	}
	return a
}

func run(name string) (string, error) { return name, errors.New("no") }

func asked() string {
	a := probe("a")
	if a.gone != "" {
		return a.gone
	}
	return a.out
}

func askedByMethod() string {
	a := probe("a")
	if a.ok() {
		return a.out
	}
	return ""
}

func askedInside() string { return probe("a").text() }

func handedOn() string {
	a := probe("a")
	fmt.Println(a.out)
	return show(a)
}

func show(a answer) string { return a.gone + a.out }

func passedOn() string {
	a := probe("a")
	return pass(a, 2) + a.out
}

func pass(a answer, n int) string {
	if n > 0 {
		return pass(a, n-1)
	}
	return show(a)
}

func printed() string {
	a := probe("a")
	fmt.Println(a)
	return a.out
}

func (a answer) warn() {
	if !a.ok() {
		fmt.Println(a.gone)
	}
}

func warned() string {
	a := probe("a")
	a.warn()
	return a.out
}

func copied() string {
	a := probe("a")
	b := a
	if b.gone != "" {
		return b.gone
	}
	return a.out
}

func askedThroughAVariable() string {
	a := probe("a")
	works := a.ok()
	if !works {
		return ""
	}
	return a.out
}

type facts struct{ first answer }

func keptForLater(f *facts) string {
	a := probe("a")
	f.first = a
	return a.out
}

func given() answer {
	a := probe("a")
	a.name = "b"
	return a
}

// askedElsewhereFilled reads what another function put there, and asks it.
func askedElsewhereFilled(f *facts) string {
	if !f.first.ok() {
		return ""
	}
	return f.first.out
}

func askedFromList(all []answer) []string {
	var out []string
	for _, a := range all {
		if a.ok() {
			out = append(out, a.out)
		}
	}
	return out
}

func askedThenCopied(a answer) string {
	if a.gone != "" {
		return a.gone
	}
	b := a
	return b.out
}

// printer is no answer: it notes its own failure as it goes, and is asked at the end.
type printer struct { // want printer:"notes failures as it goes"
	lines int
	err   error
}

func (p *printer) print(s string) {
	if _, err := fmt.Println(s); err != nil {
		p.err = err
	}
}

func counted(p *printer) int { return p.lines }

type page struct{ to *printer }

// countedInField reads the printer another function put there.
func countedInField(p page) int { return p.to.lines }

// session hands its failure's address to a writer, which notes one there as it goes.
type session struct { // want session:"notes failures as it goes"
	lines  int
	failed error
	out    writer
}

type writer struct{ failed *error }

func open() *session {
	s := &session{}
	s.out = writer{failed: &s.failed}
	return s
}

func linesOf(s *session) int { return s.lines }

// held is an answer kept by pointer, and asked.
type held struct {
	out string
	err error
}

func askedByPointer(h *held) (string, error) { return h.out, h.err }

// linesElsewhere reads a printer whose type another package declares.
func linesElsewhere(p *elsewhere.Printer) int { return p.Lines }

func askedElsewhere(h *elsewhere.Held) (string, error) { return h.Out, h.Err }

func askedByMethodElsewhere(h *elsewhere.Held) string {
	if !h.Good() {
		return ""
	}
	return h.Shout()
}

func handedElsewhere(h *elsewhere.Held) string { return elsewhere.ShowAsked("a", h) }

func askedWordsElsewhere() string {
	n := elsewhere.Note("a")
	if n.Why != "" {
		return n.Why
	}
	return n.Out
}

func askedByIndex(all []answer, i int) string {
	if all[i].gone != "" {
		return all[i].gone
	}
	return all[i].out
}

// fillList puts records in a list, which its reader asks.
func fillList(all []answer) {
	for i := range all {
		all[i] = probe("a")
	}
}

// failed is an error itself: the caller holds the failure, not a record of it.
type failed struct {
	name  string
	cause error
}

func (f *failed) Error() string { return f.name + ": " + f.cause.Error() }

func fail(name string) *failed { return &failed{name: name, cause: errors.New("no")} }

func named() string {
	f := fail("a")
	return f.name
}

// note holds no error: its text is a remark.
type note struct{ title, text string }

func newNote(title string) note { return note{title: title, text: "a remark"} }

func titled() string {
	n := newNote("a")
	return n.title
}
