// Package semgrepreport is the fixture's owner of a semgrep run's judgement. Its judges take the
// status as an int; a run inside the package is held to the same rule as one outside it.
package semgrepreport

import (
	"errors"

	"fix/qa/internal/proc"
)

// ExitError judges a run's exit status: 0 and 1 pass.
func ExitError(code int, report, stderr string) error {
	if code < 2 {
		return nil
	}
	return errors.New(report + stderr)
}

// NonzeroExitError judges a run's exit status: only 0 passes.
func NonzeroExitError(code int, report, stderr string) error {
	if code == 0 {
		return nil
	}
	return errors.New(report + stderr)
}

// scan runs semgrep in JSON mode and hands the status to the package's own judge.
func scan() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	return ExitError(res.Code, res.Stdout, res.Stderr)
}

// probePassed is a local helper of the owner that compares the status: not a judge.
func probePassed(code int) bool { return code == 0 }

// probed judges through the owner's local helper, which only ExitError and NonzeroExitError may be.
func probed() error {
	r, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if !probePassed(r.Code) { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(r.Stderr)
	}
	return nil
}

// selfJudged runs semgrep in JSON mode inside the owner and compares the status itself.
func selfJudged() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if res.Code != 0 { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(res.Stderr)
	}
	return nil
}
