// Package beyondfold keeps the shapes of the class the rule does not judge, as the record of what
// was left out (CLAUDE/GoProjectRules.md, project_error_folded_to_absence, Known limits). No
// finding is wanted here, and each one carries the hazard.
package beyondfold

import (
	"errors"
	"fmt"
)

// ErrBusy is a sentinel the callee names for one refusal.
var ErrBusy = errors.New("busy")

func lookup(string) (string, error) { return "", nil }

// HeldCondition tests the error into a variable, so the if's condition names no error.
func HeldCondition(id string) error {
	_, err := lookup(id)
	failed := err != nil
	if failed {
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// WiderCondition joins the test with another, so the condition is not only a test for nil.
func WiderCondition(id string) error {
	if _, err := lookup(id); err != nil && !errors.Is(err, ErrBusy) {
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}
