// Package execx stands in for the kit's execx: an exit error, a result and the non-zero test.
package execx

import "errors"

// ExitError is a command that ran and exited non-zero.
type ExitError struct {
	Name   string
	Code   int
	Stderr string
}

func (e *ExitError) Error() string { return e.Name + " exited" }

// Result is what a finished command produced.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// ExitedNonZero is whether err is a program that ended itself with a non-zero status.
func ExitedNonZero(err error) bool {
	var exit *ExitError
	return errors.As(err, &exit)
}
