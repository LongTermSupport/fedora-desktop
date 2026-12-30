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

// JoinedKind asks for the one kind in the condition, so the claim is made for absence alone.
func JoinedKind(id string) error {
	if _, err := lookup(id); err != nil && errors.Is(err, ErrAbsent) {
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldBefore returns every error that is not absence first, so the joined test stands for a file
// that is not there or is not usable.
func ToldBefore(path string) error {
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err != nil || info.IsDir() {
		return fmt.Errorf("%s is missing", path)
	}
	return nil
}

// JoinedHeld asks for the one kind through a variable.
func JoinedHeld(id string) error {
	_, err := lookup(id)
	gone := errors.Is(err, ErrAbsent)
	if err != nil && gone {
		return fmt.Errorf("record %s is not there", id)
	}
	return err
}

// JoinedEqualKind reaches its else only with the one kind.
func JoinedEqualKind(id string) error {
	if _, err := lookup(id); err == nil || !errors.Is(err, ErrAbsent) {
		return err
	} else {
		return fmt.Errorf("record %s is not there", id)
	}
}

// ToldWithDefer has a deferred closure that sets the error after the claim is made.
func ToldWithDefer(path string, end func() error) (err error) {
	defer func() { err = errors.Join(err, end()) }()
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err != nil || info.IsDir() {
		return fmt.Errorf("%s is missing", path)
	}
	return nil
}

// JoinedOrTold claims absence, for an empty answer or an error, only after the error was told.
func JoinedOrTold(id string) error {
	if got, err := lookup(id); err != nil || got == "" {
		if err != nil && !errors.Is(err, ErrAbsent) {
			return err
		}
		return fmt.Errorf("record %s is not there", id)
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

const codeUnknown = "unknown"

type invalidError struct{ code string }

func (e *invalidError) Error() string { return e.code }

// DefaultNotAbsent picks one type and says nothing of absence for the rest.
func DefaultNotAbsent(id string) string {
	_, err := lookup(id)
	if err != nil {
		code := codeUnknown
		if inv, isInvalid := errors.AsType[*invalidError](err); isInvalid {
			code = inv.code
		}
		return code
	}
	return ""
}

// DefaultWrapped handles one type and wraps the rest.
func DefaultWrapped(id string) error {
	if _, err := lookup(id); err != nil {
		var inv *invalidError
		if errors.As(err, &inv) {
			return fmt.Errorf("record %s is not there: %w", id, err)
		}
		return fmt.Errorf("looking up %s: %w", id, err)
	}
	return nil
}

// NegatedGuard returns every error that is not absence, so the claim is made for absence alone.
func NegatedGuard(path string) error {
	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return fmt.Errorf("%s is missing", path)
	}
	return nil
}

// ElseOfNegated claims absence in the else of a negated test.
func ElseOfNegated(path string) error {
	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		} else {
			return fmt.Errorf("%s is missing", path)
		}
	}
	return nil
}

// SwitchGuarded claims absence only in the case that tested for it.
func SwitchGuarded(path string) error {
	if _, err := os.Stat(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("%s is missing", path)
		default:
			return err
		}
	}
	return nil
}

// TypeSwitchGuarded claims absence only in the case of the absent type.
func TypeSwitchGuarded(id string) error {
	if _, err := lookup(id); err != nil {
		switch err.(type) {
		case *notThere:
			return fmt.Errorf("record %s is not there", id)
		default:
			return err
		}
	}
	return nil
}

// ElseIfChain claims absence in the arm that tested for it.
func ElseIfChain(path string) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return err
		} else if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s is missing", path)
		}
		return err
	}
	return nil
}

// Derived keeps the examination in a variable and claims absence only under it.
func Derived(id string, say func(string)) {
	if _, err := lookup(id); err != nil {
		gone := errors.Is(err, ErrAbsent)
		if gone {
			say("the record is gone")
		}
	}
}

// DerivedPair keeps the examination in two variables of one multi-value assignment.
func DerivedPair(id string, show func(string)) error {
	if _, err := lookup(id); err != nil {
		_, own := errors.AsType[*usageError](err)
		_, other := errors.AsType[*notThere](err)
		if own || other {
			show(usageText)
		}
		return err
	}
	return nil
}
