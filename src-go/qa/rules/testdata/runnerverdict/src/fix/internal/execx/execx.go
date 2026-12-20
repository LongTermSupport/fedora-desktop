// Package execx is src-go's runner.
package execx

import (
	"context"
	"syscall"
)

// Cmd is a command to run.
type Cmd struct{ Name string }

// Result is what a command left.
type Result struct {
	Stdout   []byte
	ExitCode int
}

// ExitError is a command that ran and exited non-zero, or was killed (Code -1, Signal set).
type ExitError struct {
	Code   int
	Signal syscall.Signal
}

func (e *ExitError) Error() string { return "exit" }

// Runner runs a command.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}
