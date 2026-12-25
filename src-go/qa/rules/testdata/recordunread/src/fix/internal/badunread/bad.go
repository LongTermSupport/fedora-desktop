// Package badunread reads what a record holds and never asks whether it failed.
package badunread

import (
	"errors"
	"fmt"
	"strings"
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

// asker takes the probe as a value, as a test's fake would be given.
func asker(ask func(string) answer) string {
	a := ask("a") // want `project_record_failure_unread`
	return a.out
}
