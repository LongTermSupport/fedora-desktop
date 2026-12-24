// Package proc is the fixture's runner: a Result whose Code is the command's exit status.
package proc

// Result is what a command left.
type Result struct {
	Stdout, Stderr string
	Code           int
	TimedOut       bool
}

// Run runs nothing; the fixture is only type-checked.
func Run(argv ...string) (Result, error) { return Result{Stdout: argv[0]}, nil }
