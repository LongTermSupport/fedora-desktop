// Package semgrepreport is the fixture's owner of a semgrep run's judgement: it may compare the
// exit status.
package semgrepreport

import (
	"errors"

	"fix/qa/internal/proc"
)

// ExitError judges a run's exit status.
func ExitError(code int, report, stderr string) error {
	if code < 2 {
		return nil
	}
	return errors.New(report + stderr)
}

// scan runs semgrep in JSON mode and judges it here, where the judgement lives.
func scan() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return ExitError(res.Code, res.Stdout, res.Stderr)
	}
	return nil
}
