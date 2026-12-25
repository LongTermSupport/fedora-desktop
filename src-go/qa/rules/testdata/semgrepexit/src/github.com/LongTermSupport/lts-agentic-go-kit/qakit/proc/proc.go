// Package proc stands in for the kit's process runner.
package proc

// Result is what a command left.
type Result struct {
	Stdout, Stderr string
	Code           int
	TimedOut       bool
}

// Run runs nothing; the fixture is only type-checked.
func Run(argv ...string) (Result, error) { return Result{Stdout: argv[0]}, nil }
