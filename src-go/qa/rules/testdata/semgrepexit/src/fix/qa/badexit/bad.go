// Package badexit judges JSON-mode semgrep runs by their exit status itself.
package badexit

import (
	"errors"
	"fmt"

	"fix/qa/internal/proc"
)

const program = "semgrep"

// scan is issue #706: an abnormal exit printed with stderr only.
func scan() error {
	res, err := proc.Run("semgrep", "--json", "--quiet", ".")
	if err != nil {
		return err
	}
	if res.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		return fmt.Errorf("semgrep failed (exit %d)\n%s", res.Code, res.Stderr)
	}
	return nil
}

// toFile writes its report to a file and judges any nonzero exit, the operand on the right.
func toFile(out string) error {
	run, err := proc.Run(program, "--json-output", out, ".")
	if err != nil {
		return err
	}
	if 0 != run.Code { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(run.Stderr)
	}
	return nil
}

// toFileEq names the report in the flag's own word.
func toFileEq() error {
	res, err := proc.Run("semgrep", "--json-output=r.json", ".")
	if err != nil {
		return err
	}
	switch res.Code { // want `semgrep's exit status judged outside semgrepreport`
	case 0, 1:
		return nil
	}
	return errors.New(res.Stderr)
}

// copied defers the comparison through a variable, by definition and by declaration.
func copied() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	code := res.Code // want `semgrep's exit status judged outside semgrepreport`
	var again = res.Code // want `semgrep's exit status judged outside semgrepreport`
	if code+again > 3 {
		return errors.New(res.Stderr)
	}
	return nil
}

// pointer judges through a pointer and parentheses, in a tagless switch.
func pointer() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	p := &res
	switch {
	case (p.Code) > 1: // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(p.Stderr)
	}
	return nil
}
