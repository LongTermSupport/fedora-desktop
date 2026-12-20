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
	// NOT CAUGHT (referred to the owner): the field is judged by the selection's receiver type,
	// which here is wrapped, not proc.Result, although the field read is proc.Result's own Code.
	if w.Code >= 2 {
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
	// NOT CAUGHT (referred to the owner): the scope asks for a constant exactly "semgrep", and a
	// constant path is not compared by its base name.
	if r.Code >= 2 {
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
	// NOT CAUGHT (referred to the owner): only the current package's variable initialisers are
	// read, and reaching another package's needs an object fact exported for its variable.
	if r.Code >= 2 {
		return errors.New(r.Stderr)
	}
	return nil
}
