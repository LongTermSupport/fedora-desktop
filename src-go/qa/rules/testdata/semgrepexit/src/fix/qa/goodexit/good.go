// Package goodexit hands JSON-mode semgrep runs to semgrepreport, and judges other runs itself.
package goodexit

import (
	"errors"
	"fmt"

	"fix/qa/internal/proc"
	"fix/qa/internal/semgrepreport"
)

// result carries a check's verdict on.
type result struct {
	output string
	code   int
}

// scan hands the status to the judge, and formats it into the error that judge returned.
func scan() (result, error) {
	res, err := proc.Run("semgrep", "--json", "--quiet", ".")
	if err != nil {
		return result{}, err
	}
	if err := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); err != nil {
		return result{}, fmt.Errorf("on the files (exit %d): %w", res.Code, err)
	}
	return result{output: res.Stdout}, nil
}

// strict hands the status to the judge for a gate that takes exit 1 as a failure too.
func strict(out string) error {
	run, err := proc.Run("semgrep", "--json-output", out, ".")
	if err != nil {
		return err
	}
	return semgrepreport.NonzeroExitError(run.Code, out, run.Stderr)
}

// judgedFailure carries the status in a literal only where the judge has already returned the
// run's failure for that same result.
func judgedFailure() (result, error) {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return result{}, err
	}
	if exitErr := semgrepreport.ExitError(res.Code, res.Stdout, res.Stderr); exitErr != nil {
		return result{output: exitErr.Error(), code: res.Code}, nil
	}
	return result{output: res.Stdout}, nil
}

// strictFailure calls the judge in the condition itself, and carries the status positionally.
func strictFailure(out string) result {
	run, err := proc.Run("semgrep", "--json-output", out, ".")
	if err != nil {
		return result{output: err.Error()}
	}
	if semgrepreport.NonzeroExitError(run.Code, out, run.Stderr) != nil {
		return result{out, run.Code}
	}
	return result{output: out}
}

// timedOut carries the status in a literal only for a run whose deadline passed.
func timedOut() result {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return result{output: err.Error()}
	}
	if res.TimedOut {
		return result{output: res.Stdout, code: res.Code}
	}
	return result{output: res.Stdout}
}

// version runs semgrep in text mode, which writes its errors to stderr.
func version() error {
	res, err := proc.Run("semgrep", "--version")
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return errors.New(res.Stderr)
	}
	return nil
}

// git is another program: its status is its own to judge.
func git() error {
	res, err := proc.Run("git", "status", "--json")
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return errors.New(res.Stderr)
	}
	return nil
}

// other is a Code field of another type.
type other struct{ Code int }

// otherCode compares a field that is not a run's status.
func otherCode(o other) bool {
	_, err := proc.Run("semgrep", "--json", ".")
	return err == nil && o.Code > 1
}
