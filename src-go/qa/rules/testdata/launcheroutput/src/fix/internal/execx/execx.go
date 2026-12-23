// Package execx is the fixture's process seam.
package execx

import "io"

// Cmd is one command.
type Cmd struct {
	Name   string
	Args   []string
	Stdout io.Writer
	Stderr io.Writer
}
