// Package proc stands in for the kit's process runner.
package proc

import "context"

// Cmd is a command to run.
type Cmd struct{ Argv []string }

// Result is how a command ended.
type Result struct {
	Stdout   string
	Code     int
	TimedOut bool
	Leftover bool
}

// Runner runs a command.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}
