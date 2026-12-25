// Package proc stands in for the kit's process runner: its Result, with CutShort, and Runner.
package proc

import (
	"context"
	"errors"
)

// Cmd is a command to run.
type Cmd struct{ Argv []string }

// Result is how a command ended: its status and the runner's own two verdicts.
type Result struct {
	Stdout, Stderr string
	Code           int
	TimedOut       bool
	Leftover       bool
}

// CutShort is why the run is not the command's own exit, or nil.
func (r Result) CutShort() error {
	if r.TimedOut || r.Leftover {
		return errors.New("cut short")
	}
	return nil
}

// Runner runs a command.
type Runner interface {
	Run(ctx context.Context, cmd Cmd) (Result, error)
}
