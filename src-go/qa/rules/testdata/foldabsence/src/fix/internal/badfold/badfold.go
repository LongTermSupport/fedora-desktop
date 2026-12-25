// Package badfold says "not there" for every error of a call that has more than one.
package badfold

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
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

// Plain asserts absence after the call, in the failure branch of a not-nil test.
func Plain(id string) error {
	_, err := lookup(id)
	if err != nil { // want `error is read as absence`
		return fmt.Errorf("record %s does not exist", id)
	}
	return nil
}

// ElseBranch asserts absence in the else of a nil test: that is the failure branch.
func ElseBranch(id string) (string, error) {
	got, err := lookup(id)
	if err == nil { // want `error is read as absence`
		got += "!"
	} else {
		return "", fmt.Errorf("record %s was not found", id)
	}
	return got, nil
}

const multiLine = `the record is missing:
look in the store, then run the command again`

// MultiLine claims absence in a message that runs over several lines.
func MultiLine(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		return errors.New(multiLine)
	}
	return nil
}

// Finder looks a program up through a field, which may be any function.
type Finder struct {
	LookPath func(string) (string, error)
}

// Field says "not installed" for every error of a function it cannot see into.
func (f Finder) Field(name string) error {
	if _, err := f.LookPath(name); err != nil { // want `error is read as absence`
		return fmt.Errorf("%s is not installed", name)
	}
	return nil
}

// Dynamic looks a name up that may hold a slash, so the error may be a stat failure.
func Dynamic(name string) error {
	if _, err := exec.LookPath(name); err != nil { // want `error is read as absence`
		return fmt.Errorf("%s is not installed", name)
	}
	return nil
}

const codeMissing = "missing"

// ErrBusy is a sentinel the callee names for one refusal.
var ErrBusy = errors.New("busy")

type invalidError struct{ code string }

func (e *invalidError) Error() string { return e.code }

// RereadAsType examines the error to pick one type; every other error still falls to a default that
// says missing.
func RereadAsType(id string) string {
	_, err := lookup(id)
	if err != nil { // want `error is read as absence`
		code := codeMissing
		if inv, isInvalid := errors.AsType[*invalidError](err); isInvalid {
			code = inv.code
		}
		return code
	}
	return ""
}

// RereadAs is the same shape with errors.As.
func RereadAs(id string) string {
	_, err := lookup(id)
	if err != nil { // want `error is read as absence`
		code := codeMissing
		var inv *invalidError
		if errors.As(err, &inv) {
			code = inv.code
		}
		return code
	}
	return ""
}

// IsThenFold handles one error with errors.Is and claims absence for the rest, after the if.
func IsThenFold(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		if errors.Is(err, ErrBusy) {
			return err
		}
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ElseFold claims absence in the else of the one error that was told.
func ElseFold(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		if errors.Is(err, ErrBusy) {
			return err
		} else {
			return fmt.Errorf("record %s is not there", id)
		}
	}
	return nil
}

// SwitchDefault claims absence in the default of a switch that told one error.
func SwitchDefault(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		switch {
		case errors.Is(err, ErrBusy):
			return err
		default:
			return fmt.Errorf("record %s is not there", id)
		}
	}
	return nil
}

// TypeSwitchDefault claims absence in the default of a type switch.
func TypeSwitchDefault(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		switch err.(type) {
		case *invalidError:
			return err
		default:
			return fmt.Errorf("record %s is not there", id)
		}
	}
	return nil
}

// HeldKind asks one kind before the branch and holds the answer in a variable; every other error
// is still said as absence.
func HeldKind(id string) error {
	_, err := lookup(id)
	busy := errors.Is(err, ErrBusy)
	if err != nil { // want `error is read as absence`
		if busy {
			return err
		}
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// JoinedNegated leaves one kind out in the condition; every other error is said as absence.
func JoinedNegated(id string) error {
	if _, err := lookup(id); err != nil && !errors.Is(err, ErrBusy) { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// JoinedFlag joins the test with one that asks nothing about the error.
func JoinedFlag(id string, needed bool) error {
	if _, err := lookup(id); needed && err != nil { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// JoinedOr says one absence for an empty answer and for every error.
func JoinedOr(id string) error {
	if got, err := lookup(id); err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldAnother tells the first call's errors apart; the second call's are all said as absence.
func ToldAnother(id string) error {
	_, err := lookup(id)
	if err != nil && !errors.Is(err, ErrBusy) {
		return err
	}
	got, err := lookup(id + "2")
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldAndKept says the other errors and goes on, so they still reach the claim.
func ToldAndKept(id string, say func(error)) error {
	got, err := lookup(id)
	if err != nil && !errors.Is(err, ErrBusy) {
		say(err)
	}
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldThenNested tells the first error apart, then may take another call's error in a nested block.
func ToldThenNested(id string, again bool) error {
	got, err := lookup(id)
	if err != nil && !errors.Is(err, ErrBusy) {
		return err
	}
	if again {
		_, err = lookup(id + "2")
	}
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldThenClosure tells the first error apart, then a closure made before it sets another.
func ToldThenClosure(id string) error {
	got, err := lookup(id)
	again := func() { _, err = lookup(id + "2") }
	if err != nil && !errors.Is(err, ErrBusy) {
		return err
	}
	again()
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldThenPointer tells the first error apart, then a call sets another through its address.
func ToldThenPointer(id string, fill func(*error)) error {
	got, err := lookup(id)
	if err != nil && !errors.Is(err, ErrBusy) {
		return err
	}
	fill(&err)
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldOnOnePath leaves with the other errors on one path only.
func ToldOnOnePath(id string, strict bool) error {
	got, err := lookup(id)
	if err != nil && !errors.Is(err, ErrBusy) {
		if strict {
			return err
		}
	}
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldInSwitch leaves an inner switch, not the block the claim is in.
func ToldInSwitch(id string, mode int) error {
	got, err := lookup(id)
	if err != nil && !errors.Is(err, ErrBusy) {
		switch mode {
		case 1:
			break
		}
	}
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// ToldWhenStrict leaves with the other errors only when another test holds too.
func ToldWhenStrict(id string, strict bool) error {
	got, err := lookup(id)
	if strict && !errors.Is(err, ErrBusy) {
		return err
	}
	if err != nil || got == "" { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// JoinedKindOrFlag asks for one kind or something else, so every error can reach the claim.
func JoinedKindOrFlag(id string, loose bool) error {
	if _, err := lookup(id); err != nil && (errors.Is(err, ErrBusy) || loose) { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// JoinedNested has the test inside a group of its own.
func JoinedNested(id string, needed bool) error {
	if got, err := lookup(id); needed && (err != nil || got == "") { // want `error is read as absence`
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// JoinedEqual makes the claim in the else of a joined test for no error.
func JoinedEqual(id string) error {
	if got, err := lookup(id); err == nil && got != "" { // want `error is read as absence`
		return nil
	} else {
		return fmt.Errorf("record %s is not there", id)
	}
}

// NestedStrict tells the kinds apart inside the branch only when another test holds too.
func NestedStrict(id string, strict bool) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		if strict && !errors.Is(err, ErrBusy) {
			return err
		}
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// NestedKept says the other errors inside the branch and goes on to the claim.
func NestedKept(id string, say func(error)) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		if !errors.Is(err, ErrBusy) {
			say(err)
		}
		return fmt.Errorf("record %s is not there", id)
	}
	return nil
}

// NegatedBody claims absence for every error that is not the busy one.
func NegatedBody(id string) error {
	if _, err := lookup(id); err != nil { // want `error is read as absence`
		if !errors.Is(err, ErrBusy) {
			return fmt.Errorf("record %s is not there", id)
		}
		return err
	}
	return nil
}
