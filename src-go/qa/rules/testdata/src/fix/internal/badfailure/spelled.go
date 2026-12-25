package badfailure

import (
	"fix/internal/execx"
	"fix/internal/wrapper"
)

// deferred drops the result when the function ends.
func deferred(c execx.Cmd) {
	defer execx.Probe(c) // want `a command's failure is only tested, never carried`
}

// started drops the result of a run nobody waits for.
func started(r execx.Runner) {
	go wrapper.State(r, "x") // want `a command's failure is only tested, never carried`
}

// declared keeps only whether it failed, in a variable declaration.
func declared(r execx.Runner, c execx.Cmd) string {
	var res, err = r.Run(c) // want `a command's failure is only tested, never carried`
	if err != nil {
		return "failed"
	}
	return string(res.Stdout)
}

// declaredThenReturned carries it, and marks its callers.
func declaredThenReturned(c execx.Cmd) error { // want declaredThenReturned:"returns a command's failure"
	var err error = execx.Probe(c)
	return err
}
