// Package badfold says "not there" for every error of a call that has more than one.
package badfold

import (
	"errors"
	"fmt"
	"os"
)

// ErrNoTranscript is the sentinel of an absent transcript.
var ErrNoTranscript = errors.New("no transcript")

const msgGone = "this record is gone"

func lookup(string) (string, error) { return "", nil }

// ForText is the originating shape: any error from the lookup becomes "is not there".
func ForText(id string) error {
	path, err := lookup(id)
	if err != nil { // want `error is read as absence`
		return fmt.Errorf("the conversation %s has no transcript on this host: %s is not there", id, path)
	}
	return nil
}

// ForWrapped wraps the sentinel and the error: every error is the sentinel.
func ForWrapped(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		return fmt.Errorf("%w: %w", ErrNoTranscript, err)
	}
	return nil
}

// Printed prints the cause beside the claim; the claim is still made for every error.
func Printed(path string) error {
	if _, err := os.Stat(path); err != nil { // want `error is read as absence`
		return fmt.Errorf("%s is missing: %w", path, err)
	}
	return nil
}

// Named holds the words in a constant.
func Named(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		return errors.New(msgGone)
	}
	return nil
}

// Boolean says it in a say function.
func Boolean(id string, say func(string)) bool {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		say("no such record: " + id)
		return false
	}
	return true
}

// Else asserts absence in the else of an equality test.
func Else(id string) error {
	_, err := lookup(id)
	if err != nil { // want `error is read as absence`
		return fmt.Errorf("record %s does not exist", id)
	}
	return nil
}
