// Package badexit reads a probe's non-zero exit as the negative answer, whatever ended it.
package badexit

import (
	"errors"
	"fmt"

	"fix/execx"
	"fix/proc"
)

func capture(string) (execx.Result, error) { return execx.Result{}, nil }

func say(string) {}

func failed(string, error) {}

// UserTool is the originating shape (issue #719): the probe runs through sudo and a login
// shell, and any non-zero exit of the three is "not installed, skipping".
func UserTool(name string) {
	if _, err := capture("command -v " + name); err != nil {
		if execx.ExitedNonZero(err) { // want `project_exit_folded_to_absence`
			say(name + " not installed, skipping")
			return
		}
		failed(name, err)
		return
	}
}

// Present returns the negative answer, with no error, for every non-zero exit.
func Present(name string) (bool, error) {
	_, err := capture(name)
	if err == nil {
		return true, nil
	}
	if execx.ExitedNonZero(err) { // want `project_exit_folded_to_absence`
		return false, nil
	}
	return false, err
}

func state() (string, error) { return "", nil }

// Building is the negated test: every fault returns, and the answer after it is given for
// every non-zero exit, a pgrep that could not run its pattern included.
func Building() (bool, error) {
	_, err := capture("pgrep")
	if err == nil {
		return true, nil
	}
	if !execx.ExitedNonZero(err) { // want `project_exit_folded_to_absence`
		return false, fmt.Errorf("pgrep: %w", err)
	}
	s, err := state()
	if err != nil {
		return false, err
	}
	return s == "activating", nil
}

// Lines skips a line for any non-zero exit of its probe.
func Lines(lines []string) []string {
	var out []string
	for _, l := range lines {
		res, err := proc.Run("git", "rev-parse", "--verify", "--quiet", l)
		if err != nil {
			return nil
		}
		if res.Code != 0 { // want `project_exit_folded_to_absence`
			continue
		}
		out = append(out, l)
	}
	return out
}

// Owner is a success test with no other path: any other exit leaves the owner empty.
func Owner() string {
	owner := ""
	res, err := proc.Run("git", "remote", "get-url", "origin")
	if err == nil && res.Code == 0 { // want `project_exit_folded_to_absence`
		owner = res.Stdout
	}
	return owner
}

// Name returns an empty answer for a code above zero.
func Name() (string, error) {
	res, err := proc.Run("id", "-un")
	if err != nil {
		return "", err
	}
	if res.Code > 0 { // want `project_exit_folded_to_absence`
		return "", nil
	}
	return res.Stdout, nil
}

// Checked says a non-zero exit is fine: the caller goes on.
func Checked() error {
	res, err := capture("systemctl is-active x")
	if err != nil && !execx.ExitedNonZero(err) {
		return err
	}
	if 0 != res.ExitCode { // want `project_exit_folded_to_absence`
		return nil
	}
	return errors.New("x is running")
}

// Switched gives the negative answer in a case.
func Switched() (bool, error) {
	res, err := proc.Run("findmnt", "/x")
	switch {
	case err != nil:
		return false, err
	case res.Code != 0: // want `project_exit_folded_to_absence`
		return false, nil
	}
	return true, nil
}

// Either folds a failed start and a non-zero exit into one answer.
func Either() bool {
	res, err := proc.Run("pgrep", "x")
	if err != nil || res.Code != 0 { // want `project_exit_folded_to_absence`
		return false
	}
	return true
}

// Said claims absence and goes on.
func Said() {
	_, err := capture("pgrep x")
	if execx.ExitedNonZero(err) { // want `project_exit_folded_to_absence`
		say("x is not running")
	}
}

// PrintedCause prints the cause beside the claim; the claim is still made for every exit.
func PrintedCause() {
	_, err := capture("flatpak info x")
	if execx.ExitedNonZero(err) { // want `project_exit_folded_to_absence`
		say(fmt.Sprintf("x not installed (%v)", err))
		return
	}
}

// Elsewise answers in the else of a success test.
func Elsewise() (bool, error) {
	res, err := proc.Run("test", "-r", "x")
	if err != nil {
		return false, err
	}
	if res.Code == 0 { // want `project_exit_folded_to_absence`
		say("readable")
	} else {
		return false, nil
	}
	return true, nil
}

// DebugInfo is the tripwire's shape: a command run's bare error, after the one fault it tells,
// is "not installed" for every other exit and failure.
func DebugInfo() string {
	info, err := capture("flatpak info x.Debug")
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		return "unknown"
	case err != nil: // want `project_exit_folded_to_absence`
		return "not installed: " + string(info.Stderr)
	}
	return "installed"
}

// BareIf says absence on a run's bare error in an if.
func BareIf() {
	if _, err := proc.Run("pgrep", "x"); err != nil { // want `project_exit_folded_to_absence`
		say("x is not running")
	}
}

// Literal gives a negative answer in a func literal.
func Literal() func() bool {
	return func() bool {
		res, err := proc.Run("x")
		if err != nil {
			return false
		}
		if res.Code != 0 { // want `project_exit_folded_to_absence`
			return false
		}
		return true
	}
}
