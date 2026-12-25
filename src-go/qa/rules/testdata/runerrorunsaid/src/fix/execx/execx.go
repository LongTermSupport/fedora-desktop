// Package execx stands in for the kit's execx: the runner, its result and its exit error.
package execx

import (
	"context"
	"errors"
)

// Cmd is one command.
type Cmd struct{ Name string }

// Result is what a finished command produced.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Runner runs a command.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}

// ExitError is a command that ran and exited non-zero, or was killed by a signal.
type ExitError struct {
	Name   string
	Code   int
	Signal int
	Stderr string
}

func (e *ExitError) Error() string { return e.Name + " exited" }

// ExitedNonZero is whether err is a program that ended itself with a non-zero status.
func ExitedNonZero(err error) bool {
	var exit *ExitError
	return errors.As(err, &exit) && exit.Signal == 0
}

// Exit is how a foreground command ended.
type Exit struct {
	Code   int
	Signal int
}

// Foregrounder runs a command in the terminal's foreground.
type Foregrounder interface {
	Foreground(c Cmd) (Exit, error)
}

// Combined runs c and gives its two outputs as one text.
func Combined(ctx context.Context, r Runner, c Cmd) (string, error) {
	res, err := r.Run(ctx, c)
	return string(res.Stdout) + string(res.Stderr), err
}
