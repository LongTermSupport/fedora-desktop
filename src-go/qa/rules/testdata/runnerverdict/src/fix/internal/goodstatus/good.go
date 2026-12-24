// Package goodstatus returns a child's status with the runner's verdict beside it: none is
// flagged.
package goodstatus

import (
	"context"
	"errors"

	"fix/internal/execx"
)

// errBound is the runner's own verdict that the bound ended the run.
var errBound = errors.New("the bound ended the run")

// outcome is the child's status and the runner's verdict about the run, apart.
type outcome struct {
	status   int
	timedOut bool
}

// statusOf returns the child's own status, 0 for a run with no error, and the bound as a field.
func statusOf(parent, bounded context.Context, err error) (outcome, error) {
	switch {
	case err == nil:
		return outcome{}, nil
	case parent.Err() != nil:
		return outcome{}, parent.Err()
	case errors.Is(bounded.Err(), context.DeadlineExceeded):
		return outcome{timedOut: true}, nil
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		return outcome{status: exit.Code}, nil
	}
	return outcome{}, err
}

// code returns 0 where the runner reported no error: the child's own success.
func code(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		return exit.Code, nil
	}
	return 0, err
}

// bounded returns the bound as an error, never as a status.
func bounded(ctx context.Context, err error) (int, error) {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return 0, errBound
	}
	return code(err)
}

// shellStatus is the shell's spelling of the child's own end: 128 plus the signal that ended it.
func shellStatus(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	exit, ok := errors.AsType[*execx.ExitError](err)
	switch {
	case !ok:
		return 0, err
	case exit.Signal != 0:
		return 128 + int(exit.Signal), nil
	}
	return exit.Code, nil
}

// signalled is the same spelling for an exit already in hand.
func signalled(exit *execx.ExitError) int {
	switch {
	case exit.Signal != 0:
		return 128 + int(exit.Signal)
	}
	return exit.Code
}

// exact reads the child's status by the tool's exact values.
func exact(err error) bool {
	exit, ok := errors.AsType[*execx.ExitError](err)
	return ok && exit.Code != 0 && exit.Code != 1
}

// guarded compares the code by order only once the signal is ruled out in the same condition
// (engine.ContainerFailed): the kill's -1 cannot reach the bound.
func guarded(err error) bool {
	exit, ok := errors.AsType[*execx.ExitError](err)
	return ok && exit.Signal == 0 && exit.Code != 0 && exit.Code < 125
}

// killed asks whether the status is the kill's -1 itself.
func killed(err error) bool {
	exit, ok := errors.AsType[*execx.ExitError](err)
	return ok && exit.Code < 0
}

// Use keeps the fixtures referenced.
var Use = []any{statusOf, bounded, shellStatus, signalled, exact, guarded, killed}
