// Package badstatus writes src-go runners' verdicts into a child's status: the shapes of the
// search's findings 3, 11 and 13.
package badstatus

import (
	"context"
	"errors"
	"os"
	"os/exec"

	"fix/internal/execx"
	"fix/internal/statuslib"
)

const (
	timedOut    = 124
	sentinel    = -1
	endedStatus = 1
)

// unitStatus is metadeploy's exec at the red commit (finding 3): a start failure is 127. The
// default 0 is flagged by calibration, whichever branches follow: here it survives only on a nil
// error and on exec.ErrWaitDelay, both the unit's own 0, but whether a default reaches a reader on
// a path where no child exited depends on every later branch, which the rule does not follow
// (the declared form below is the same default with a start failure falling through to it).
func unitStatus(ctx context.Context, r execx.Runner, c execx.Cmd) int {
	_, runErr := r.Run(ctx, c)
	status := 0 // want `a status that starts at 0, a success no child reported, before it holds a child's exit status`
	if exit, ok := errors.AsType[*execx.ExitError](runErr); ok {
		status = exit.Code
	} else if runErr != nil && !errors.Is(runErr, exec.ErrWaitDelay) {
		status = 127 // want `127, a value the runner decided`
	}
	return status
}

// declared is unitStatus with the default left to the declaration.
func declared(err error) int {
	var code int // want `code defaults to 0, a status no child gave, before it holds a child's exit status`
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		code = exit.Code
	}
	return code
}

// inner is the status line's runner (finding 11): its timeout sentinel shares -1 with SIGHUP.
func inner(ctx, bounded context.Context, err error) (string, int, error) {
	if ctx.Err() != nil {
		return "", 0, ctx.Err()
	}
	if errors.Is(context.Cause(bounded), context.DeadlineExceeded) {
		return "", sentinel, nil // want `-1, a value the runner decided`
	}
	exitErr, isExit := errors.AsType[*execx.ExitError](err)
	switch {
	case err == nil:
		return "out", 0, nil
	case !isExit:
		return "", 127, nil // want `127, a value the runner decided`
	}
	return "out", exitErr.Code, nil
}

// statusOf is vmtest's (finding 13): the bound is 124, which a reader takes as the program's.
func statusOf(parent, bounded context.Context, err error) (int, error) {
	switch {
	case err == nil:
		return 0, nil
	case parent.Err() != nil:
		return 0, parent.Err()
	case errors.Is(bounded.Err(), context.DeadlineExceeded):
		return timedOut, nil // want `124, a value the runner decided`
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		return exit.Code, nil
	}
	return 0, err
}

// stream hands statusOf's status straight on.
func stream(parent, bounded context.Context, r execx.Runner) (int, error) {
	_, err := r.Run(bounded, execx.Cmd{})
	return statusOf(parent, bounded, err)
}

// attended ends a run the harness gave up on as status 1 (vmtest's consumer, finding 13): the
// status comes from stream, a function of this package.
func attended(parent, bounded context.Context, r execx.Runner, refused bool) (int, error) {
	rc, err := stream(parent, bounded, r)
	if err != nil {
		return 0, err
	}
	if refused {
		return endedStatus, nil // want `1, a value the runner decided`
	}
	return rc, nil
}

// sessionRun reads its status from a file, so nothing in it holds a child's status; provision
// returns it where stream's status goes, which makes its result a status too.
func sessionRun(finished bool, err error) (int, error) {
	if err != nil || !finished {
		return timedOut, err // want `124, a value the runner decided`
	}
	return 3, nil // want `3, a value the runner decided`
}

// provision returns either way of running as the provisioning status.
func provision(parent, bounded context.Context, r execx.Runner, inSession bool) (int, error) {
	if inSession {
		return sessionRun(true, nil)
	}
	return stream(parent, bounded, r)
}

// imported takes its status from another package's function, through that package's fact.
func imported(err error, bound bool) (int, error) {
	code, cerr := statuslib.StatusOf(err)
	if bound {
		code = timedOut // want `124, a value the runner decided`
	}
	return code, cerr
}

// processState reads the status from os.ProcessState and marks a kill of its own.
func processState(ps *os.ProcessState, killed bool) int {
	if killed {
		return 137 // want `137, a value the runner decided`
	}
	return ps.ExitCode()
}

// resultField reads execx.Result's status and rewrites it.
func resultField(res execx.Result, bound bool) execx.Result {
	if bound {
		res.ExitCode = timedOut // want `the runner's exit status rewritten outside the runner`
	}
	return res
}

// orderedExit reads an ExitError's code by order: a killed command's -1 is below every bound.
func orderedExit(err error) bool {
	exit, ok := errors.AsType[*execx.ExitError](err)
	return ok && exit.Code >= 2 // want `an exit status compared by order`
}

// positive is promptgit's read at the red commit. Flagged by calibration, whichever branch
// follows the comparison: there the -1 of a kill fell on the failure side, but which side a
// kill's sentinel lands on is decided by the runner's choice of sentinel, not by the reader.
func positive(err error) bool {
	exit, ok := errors.AsType[*execx.ExitError](err)
	return ok && exit.Code > 0 // want `an exit status compared by order`
}

// guardedElsewhere tests another error's signal, which does not rule out this one's kill.
func guardedElsewhere(err, other error) bool {
	exit, _ := errors.AsType[*execx.ExitError](err)
	prev, _ := errors.AsType[*execx.ExitError](other)
	return prev.Signal == 0 && exit.Code < 125 // want `an exit status compared by order`
}

// foreground is consumer-install's shape with a constant: the play's status from Foreground,
// overwritten with a value the runner decided.
func foreground(f execx.Foregrounder, stopped bool) int {
	exit, err := f.Foreground(execx.Cmd{})
	code := exit.Code
	if err != nil || stopped {
		code = 130 // want `130, a value the runner decided`
	}
	return code
}

// started reads a background command's status from Wait and writes the bound into it.
func started(s execx.Started, bound bool) (int, error) {
	status, err := s.Wait()
	if bound {
		return timedOut, err // want `124, a value the runner decided`
	}
	return status.Code, err
}

// Use keeps the fixtures referenced.
var Use = []any{foreground, started, positive, guardedElsewhere, unitStatus, declared, inner, attended, provision, imported, processState, resultField, orderedExit}
