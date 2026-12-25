// Package goodunread asks a record whether it failed, or hands it to code that can.
package goodunread

import (
	"errors"
	"fmt"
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

func given() answer {
	a := probe("a")
	a.name = "b"
	return a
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
