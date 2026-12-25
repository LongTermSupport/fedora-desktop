// Package badunread reads what a record holds and never asks whether it failed.
package badunread

import (
	"errors"
	"fmt"
	"strings"

	"fix/internal/elsewhere"
)

// answer keeps an error in a text field, known as a failure because probe puts an error there.
type answer struct {
	out  string
	gone string
}

func (a answer) both() string { return a.out + "!" }

func probe(name string) answer {
	out, err := run(name)
	a := answer{out: out}
	if err != nil {
		a.gone = fmt.Sprintf("%s did not run: %v", name, err)
	}
	return a
}

// part keeps the error itself.
type part struct {
	lines []string
	err   error
}

func read(name string) part {
	out, err := run(name)
	return part{lines: strings.Split(out, "\n"), err: err}
}

func run(name string) (string, error) { return name, errors.New("no") }

type facts struct{ first, second answer }

func field() string {
	a := probe("a") // want `project_record_failure_unread`
	return a.out
}

func method() bool {
	a := probe("a") // want `project_record_failure_unread`
	return strings.Contains(a.both(), "yes")
}

func errorField() int {
	p := read("a") // want `project_record_failure_unread`
	return len(p.lines)
}

func kept(f *facts) bool {
	f.first = probe("a") // want `project_record_failure_unread`
	f.second = probe("b")
	return f.first.out == "yes" && f.second.gone == ""
}

func declared() string {
	var a = probe("a") // want `project_record_failure_unread`
	return a.out
}

func direct() string {
	return probe("a").out // want `project_record_failure_unread`
}

func directMethod() string {
	return probe("a").both() // want `project_record_failure_unread`
}

func show(a answer) string { return a.out } // want `project_record_failure_unread`

func shownInPart() string {
	a := probe("a") // want `project_record_failure_unread`
	return show(a)
}

func shownInPartAtOnce() string {
	return show(probe("a")) // want `project_record_failure_unread`
}

// again only calls itself with the record, which asks nothing.
func again(a answer, n int) string {
	if n > 0 {
		return again(a, n-1) // want `project_record_failure_unread`
	}
	return a.out
}

func roundAndRound() string {
	a := probe("a") // want `project_record_failure_unread`
	return again(a, 2)
}

func thrownAway() string {
	a := probe("a") // want `project_record_failure_unread`
	_ = a
	return a.out
}

func copied() string {
	a := probe("a") // want `project_record_failure_unread`
	b := a
	return b.out
}

func (a answer) mentions() string {
	_ = a.gone
	return a.out
}

func byMention() string {
	a := probe("a") // want `project_record_failure_unread`
	return a.mentions()
}

func askedForNothing() string {
	a := probe("a") // want `project_record_failure_unread`
	why := a.gone
	_ = why
	return a.out
}

// twoOfOneName asks the second a, which says nothing of the first.
func twoOfOneName(first bool) string {
	if first {
		a := probe("a") // want `project_record_failure_unread`
		return a.out
	}
	a := probe("b")
	if a.gone != "" {
		return a.gone
	}
	return a.out
}

// pair puts its error in by place, not by name.
type pair struct{ out, gone string }

func both(name string) pair {
	out, err := run(name)
	return pair{out, fmt.Sprint(err)}
}

func byPlace() string {
	p := both("a") // want `project_record_failure_unread`
	return p.out
}

// asker takes the probe as a value, as a test's fake would be given.
func asker(ask func(string) answer) string {
	a := ask("a") // want `project_record_failure_unread`
	return a.out
}

func fill(f *facts) { f.first = probe("a") }

// filledElsewhere reads what fill put there.
func filledElsewhere(f *facts) string {
	return f.first.out // want `project_record_failure_unread`
}

var latest answer

func remember() { latest = probe("a") }

func fromPackage() string {
	return latest.out // want `project_record_failure_unread`
}

// held is an answer kept by pointer: only the function that makes it puts its failure in.
type held struct {
	out string
	err error
}

func hold(name string) *held {
	out, err := run(name)
	return &held{out: out, err: err}
}

type shelf struct{ first *held }

func stock(s *shelf) { s.first = hold("a") }

func fromPointerField(s *shelf) string {
	return s.first.out // want `project_record_failure_unread`
}

func fromPointer(h *held) string {
	return h.out // want `project_record_failure_unread`
}

// fromElsewhere reads an answer whose type another package declares.
func fromElsewhere(h *elsewhere.Held) string {
	return h.Out // want `project_record_failure_unread`
}

// built is filled by a method on a copy, which the value it is called on never sees.
type built struct {
	out string
	err error
}

func (b built) with(err error) built {
	b.err = err
	return b
}

func fromBuilt(b *built) string {
	return b.out // want `project_record_failure_unread`
}

func fromList(all []answer) string {
	for _, a := range all { // want `project_record_failure_unread`
		if a.out != "" {
			return "some"
		}
	}
	return "none"
}

// fromListByIndex reads a record where it lies in the list.
func fromListByIndex(all []answer) string {
	return all[0].out // want `project_record_failure_unread`
}

func fromMapByKey(all map[string]answer, key string) string {
	return all[key].out // want `project_record_failure_unread`
}

// worded keeps its failure in words made before they are put there.
type worded struct{ out, why string }

func word(name string) worded {
	out, err := run(name)
	why := ""
	if err != nil {
		why = "did not run: " + err.Error()
	}
	said := why
	return worded{out: out, why: said}
}

func fromWords() string {
	w := word("a") // want `project_record_failure_unread`
	return w.out
}

func fromElsewhereWords() string {
	n := elsewhere.Note("a") // want `project_record_failure_unread`
	return n.Out
}

func methodElsewhere(h *elsewhere.Held) string {
	return h.Shout() // want `project_record_failure_unread`
}

func handedElsewhere(h *elsewhere.Held) string {
	return elsewhere.Show("a", h) // want `project_record_failure_unread`
}

func fromMap(all map[string]answer) string {
	a, ok := all["a"] // want `project_record_failure_unread`
	if !ok {
		return "none"
	}
	return a.out
}
