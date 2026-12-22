// Package beyondexit keeps the shapes of the class the rule does not judge, as the record of
// what was left out (CLAUDE/GoProjectRules.md, project_exit_folded_to_absence, Known limits).
// No finding is wanted here: each one carries the hazard, and a syntactic rule cannot tell it
// from the clean form.
package beyondexit

import (
	"errors"

	"fix/execx"
	"fix/proc"
)

func say(string) {}

// ExactCode reads one code as absence; whether the carrier (sudo, findmnt, a shell) also exits
// with it needs that program's exit table.
func ExactCode() (bool, error) {
	res, err := proc.Run("sudo", "-n", "firewall-cmd", "--query-service=ftp", "--quiet")
	if err != nil {
		return false, err
	}
	if res.Code == 1 {
		return false, nil
	}
	return res.Code == 0, nil
}

// Returned is a test outside an if: the answer is a boolean returned or assigned.
func Returned(err error) bool {
	return execx.ExitedNonZero(err)
}

func probe() error { return nil }

// Wrapped is a bare err != nil read as absence where the run is behind a function that
// returns the error alone: the rule cannot see a command run there.
func Wrapped() {
	if err := probe(); err != nil {
		say("x is not installed")
	}
}

// HandedOn hands the probe's error to a call and still answers negative: the rule takes the
// call for a report, and whether it reports a failure needs the callee's meaning.
func HandedOn(log func(error)) (bool, error) {
	var exit *execx.ExitError
	_, err := proc.Run("x")
	if errors.As(err, &exit) && exit.Code != 0 {
		log(err)
		return false, nil
	}
	return true, err
}
