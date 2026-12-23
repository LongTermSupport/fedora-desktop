package badexit

import (
	"errors"
	"slices"

	"fix/qa/internal/proc"
)

// failed is a local helper that does the comparison for its caller.
func failed(code int) bool { return code >= 2 }

// helped judges through a local helper.
func helped() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if failed(res.Code) { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(res.Stderr)
	}
	return nil
}

// contained judges by membership of the passing statuses.
func contained() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if !slices.Contains([]int{0, 1}, res.Code) { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(res.Stderr)
	}
	return nil
}

// looked judges by a lookup keyed by the status.
func looked() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if !map[int]bool{0: true, 1: true}[res.Code] { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(res.Stderr)
	}
	return nil
}

// scanVar is a package-level function literal holding the run and the comparison.
var scanVar = func() error {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return err
	}
	if res.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(res.Stderr)
	}
	return nil
}

// argv is the run's argv, held in a package-level variable.
var argv = []string{"semgrep", "--json", "."}

// fromVar runs the argv the package holds and judges the status itself.
func fromVar() error {
	res, err := proc.Run(argv...)
	if err != nil {
		return err
	}
	if res.Code > 1 { // want `semgrep's exit status judged outside semgrepreport`
		return errors.New(res.Stderr)
	}
	return nil
}

// verdict carries a status to a caller that judges it.
type verdict struct {
	output string
	code   int
}

// carried hands the raw status to its caller by a return, by a literal under the run's deadline,
// which no judge saw, and rewrites it.
func carried() (verdict, int, error) {
	res, err := proc.Run("semgrep", "--json", ".")
	if err != nil {
		return verdict{}, 0, err
	}
	if res.TimedOut {
		return verdict{output: res.Stdout, code: res.Code}, 0, nil // want `semgrep's exit status judged outside semgrepreport`
	}
	res.Code = 0 // want `semgrep's exit status judged outside semgrepreport`
	return verdict{}, res.Code, nil // want `semgrep's exit status judged outside semgrepreport`
}
