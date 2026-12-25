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
