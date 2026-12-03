// Package goodfold tells absence from a failure, or claims no absence.
package goodfold

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
)

// ErrAbsent is the sentinel of an absent record.
var ErrAbsent = errors.New("absent")

func lookup(string) (string, error) { return "", nil }

// Told examines the error before the claim.
func Told(id string) error {
	_, err := lookup(id)
	if errors.Is(err, ErrAbsent) {
		return fmt.Errorf("record %s is not there", id)
	}
	if err != nil {
		return fmt.Errorf("looking up %s: %w", id, err)
	}
	return nil
}

// Nested examines it inside the failure branch.
func Nested(path string) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s is missing", path)
		}
		return err
	}
	return nil
}

// Legacy uses os.IsNotExist.
func Legacy(path string) error {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s does not exist", path)
		}
		return err
	}
	return nil
}

// Typed tests the error's type.
func Typed(id string) error {
	if _, err := lookup(id); err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			return fmt.Errorf("%s is not there", id)
		}
		return err
	}
	return nil
}

const usageText = `usage: tool [FILE]

Refuses the whole list when a name is not a branch on origin or has no archive ref.
`

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

// Usage prints the help page only for a usage error: it examines the error first.
func Usage(args []string, show func(string)) error {
	if _, err := lookup(args[0]); err != nil {
		show("ERROR: " + err.Error())
		if usage, isUsage := errors.AsType[*usageError](err); isUsage {
			show(usage.msg + usageText)
		}
		return err
	}
	return nil
}

// notThere is the callee's own type for an absent record.
type notThere struct{}

func (*notThere) Error() string { return "record not there" }

// Generic tests the error's type with the generic errors.AsType.
func Generic(id string) error {
	if _, err := lookup(id); err != nil {
		if gone, absent := errors.AsType[*notThere](err); absent {
			return fmt.Errorf("%s is not there: %s", id, gone.Error())
		}
		return err
	}
	return nil
}

// Failure claims no absence.
func Failure(id string) error {
	if _, err := lookup(id); err != nil {
		return fmt.Errorf("looking up %s failed: %w", id, err)
	}
	return nil
}

// OnPath says "not installed": exec.LookPath's only errors mean the program cannot be run from
// PATH, so that is the whole truth.
func OnPath() error {
	if _, err := exec.LookPath("sometool"); err != nil {
		return errors.New("sometool is not installed")
	}
	return nil
}

// Validation says "missing" of an argument, not of a path or a record.
func Validation(args []string) error {
	var err error
	if len(args) == 0 {
		err = errors.New("argument missing")
	}
	if err != nil {
		return fmt.Errorf("usage: %w", err)
	}
	return nil
}
