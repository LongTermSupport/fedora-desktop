// Package goodexit reads a probe's exit without taking a fault for the negative answer.
package goodexit

import (
	"errors"
	"fmt"
	"strings"

	"fix/execx"
	"fix/proc"
)

func capture(string) (execx.Result, error) { return execx.Result{}, nil }

func warn(string, error) {}

func failed(string, error) {}

// Wrapped returns a non-zero exit as an error.
func Wrapped() (bool, error) {
	_, err := capture("x")
	if execx.ExitedNonZero(err) {
		return false, fmt.Errorf("x: %w", err)
	}
	return err == nil, err
}

// Columns gives a stated default that is not a negative answer (open's tput width).
func Columns() (int, error) {
	_, err := capture("tput cols")
	if err != nil {
		if execx.ExitedNonZero(err) {
			return 80, nil
		}
		return 0, err
	}
	return 100, nil
}

// Band gives "unknown", the answer it is.
func Band() (string, error) {
	_, err := capture("iw dev")
	if execx.ExitedNonZero(err) {
		return "unknown", nil
	}
	return "5GHz", err
}

// ProbeFailed warns of the faults only; a non-zero exit is "unknown" to its callers.
func ProbeFailed(what string, err error) {
	if !execx.ExitedNonZero(err) {
		warn(what, err)
	}
}

// Stderr tells the probe's own answer from the carrier's failure by what it printed.
func Stderr() (bool, error) {
	res, err := proc.Run("flatpak", "info", "x")
	if err != nil {
		return false, err
	}
	if res.Code != 0 && strings.Contains(res.Stderr, "not installed") {
		return false, nil
	}
	if res.Code != 0 {
		return false, errors.New("flatpak info failed: " + res.Stderr)
	}
	return true, nil
}

// Failed hands the exit on to the failure recorder.
func Failed() {
	_, err := capture("x")
	if execx.ExitedNonZero(err) {
		failed("x", err)
		return
	}
}

// Ok is a success test whose other exits are an error.
func Ok() (bool, error) {
	res, err := proc.Run("x")
	if err != nil {
		return false, err
	}
	if res.Code == 0 {
		return true, nil
	}
	return false, fmt.Errorf("x exited %d: %s", res.Code, res.Stderr)
}

// Reported returns the code and output in its error.
func Reported() error {
	res, err := proc.Run("x")
	if err != nil {
		return err
	}
	switch {
	case res.Code != 0:
		return fmt.Errorf("x: %s", res.Stderr)
	}
	return nil
}

type bad struct{ reason, capture string }

// Failure returns a failure that carries the command's output.
func Failure(res proc.Result) *bad {
	switch {
	case res.Code != 0:
		return &bad{"x failed", res.Stdout + res.Stderr}
	}
	return nil
}

// Patched marks a clean exit that left a process running as a failure; every other exit is
// returned as it was.
func Patched() (proc.Result, error) {
	res, err := proc.Run("x")
	if err != nil {
		return res, err
	}
	if res.Stdout != "" && res.Code == 0 {
		res.Code = 1
	}
	return res, nil
}

type verdict struct{ failures []string }

func (v *verdict) failed(what, out string) { v.failures = append(v.failures, what+out) }

// Recorded records the exit with its output as a failure and goes on to the next.
func Recorded(v *verdict, pkgs []string) {
	for _, p := range pkgs {
		res, err := proc.Run("go", "list", p)
		if err != nil {
			return
		}
		if res.Code != 0 {
			v.failed("go list "+p, res.Stdout)
			continue
		}
	}
}

// CannotRun ends in a stated status that is not a negative answer, whatever its message says.
func CannotRun() int {
	res, err := proc.Run("python3", "-m", "unittest")
	switch {
	case err != nil:
		return 2
	case res.Code != 0 && res.Code != 1:
		warn("the runner ended without a verdict (python3 or env missing)", nil)
		return 2
	}
	return res.Code
}

// BareFailure returns a run's bare error as a failure, whatever its message says.
func BareFailure() error {
	if _, err := proc.Run("flatpak", "info", "x"); err != nil {
		return fmt.Errorf("x is not installed or flatpak failed: %w", err)
	}
	return nil
}

// BareStderr tells absence by what the probe printed.
func BareStderr() string {
	res, err := capture("flatpak info x")
	if err != nil && strings.Contains(string(res.Stderr), "not installed") {
		return "not installed"
	}
	return "installed"
}

// Distinct reads a code no carrier produces as the answer, and any other as a failure.
func Distinct() (bool, error) {
	res, err := proc.Run("sh", "-c", "command -v x >/dev/null || exit 3")
	if err != nil {
		return false, err
	}
	switch {
	case res.Code == 0:
		return true, nil
	case res.Code == 3:
		return false, nil
	}
	return false, fmt.Errorf("x: %s", res.Stderr)
}
