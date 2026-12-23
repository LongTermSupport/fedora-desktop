// Package promptgit stands in for git: its spec makes git's exit code its own, so it hands the
// code on through the named pass-through.
package promptgit

import (
	"errors"

	"fix/internal/term"
)

// ExitError is git's exit.
type ExitError struct{ Code int }

func (e ExitError) Error() string { return "exited" }

// Run keeps git's own code: clean.
func Run(err error) term.ExitCode {
	if ee, ok := errors.AsType[ExitError](err); ok {
		return term.PassThrough(ee.Code)
	}
	return term.ExitOK
}
