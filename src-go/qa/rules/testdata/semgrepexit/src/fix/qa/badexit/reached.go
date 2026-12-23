package badexit

import (
	"errors"

	"fix/qa/argvpkg"
	"fix/qa/internal/proc"
)

// wrapped embeds the runner's Result, so its Code is proc.Result's own field, promoted.
type wrapped struct {
	proc.Result
	note string
}

// embedded judges the status through a struct that embeds proc.Result.
func embedded() error {
	r, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	w := wrapped{Result: r, note: "scan"}
	if w.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(w.Stderr + w.note)
	}
	return nil
}

// byPath names semgrep by a constant path.
func byPath() error {
	r, err := proc.Run("/usr/bin/semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if r.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(r.Stderr)
	}
	return nil
}

// fromOtherPackage runs an argv another package's variable holds.
func fromOtherPackage() error {
	r, err := proc.Run(argvpkg.Argv...)
	if err != nil {
		return err
	}
	if r.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(r.Stderr)
	}
	return nil
}
