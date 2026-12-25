// Package execx stands for the kit's runner, under the path this module imports it from.
package execx

import "context"

// Cmd is a command for the runner.
type Cmd struct {
	Name string
	Args []string
}

// Result is what a command left.
type Result struct {
	Stdout   []byte
	ExitCode int
}

// Runner runs a command.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}

// Combined runs a command and gives its two streams as one text.
func Combined(ctx context.Context, r Runner, c Cmd) (string, error) {
	res, err := r.Run(ctx, c)
	return string(res.Stdout), err
}
