// Package proc stands in for the qa module's process runner: its Result and Runner.
package proc

import "context"

// Cmd is a command to run.
type Cmd struct{ Argv []string }

// Result is how a command ended: its status and the runner's own two verdicts.
type Result struct {
	Stdout, Stderr string
	Code           int
	TimedOut       bool
	Leftover       bool
}

// Runner runs a command.
type Runner interface {
	Run(ctx context.Context, cmd Cmd) (Result, error)
}
