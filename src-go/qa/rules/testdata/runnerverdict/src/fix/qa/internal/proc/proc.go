// Package proc is the qa module's runner: it builds a Result, its status and its verdicts.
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

// finish is the runner itself: it may set the status it read.
func finish(code int, killed bool) Result {
	r := Result{Code: code}
	if killed {
		r.Code = -1
	}
	return r
}

// Finish is finish, exported so the fixture is used.
func Finish(code int, killed bool) Result { return finish(code, killed) }
