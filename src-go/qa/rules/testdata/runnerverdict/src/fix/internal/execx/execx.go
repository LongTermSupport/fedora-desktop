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

// Exit is how a foreground command ended: its exit status, 128+n for a signal.
type Exit struct {
	Code   int
	Signal syscall.Signal
}

// Foregrounder runs a command on the terminal.
type Foregrounder interface {
	Foreground(c Cmd) (Exit, error)
}

// ExitStatus is how a started command ended.
type ExitStatus struct {
	Code   int
	Signal syscall.Signal
}

// Started is a command running in the background.
type Started interface {
	Wait() (ExitStatus, error)
}

// SignalError is the signal that stopped the whole run.
type SignalError struct{ Signal syscall.Signal }

func (e *SignalError) Error() string { return "received signal" }

// ExitCode is the shell's status for a process ended by the signal.
func (e *SignalError) ExitCode() int { return 128 + int(e.Signal) }
