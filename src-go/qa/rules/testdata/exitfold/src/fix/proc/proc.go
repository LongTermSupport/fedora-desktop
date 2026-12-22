// Package proc stands in for the qa module's proc: a result whose exit code is a field.
package proc

// Result is a finished command: its exit code and its output.
type Result struct {
	Code   int
	Stdout string
	Stderr string
}

// Run runs argv.
func Run(argv ...string) (Result, error) { return Result{Stdout: argv[0]}, nil }
