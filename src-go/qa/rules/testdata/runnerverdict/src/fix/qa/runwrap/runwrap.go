// Package runwrap judges a run for its callers in other packages.
package runwrap

import (
	"context"
	"errors"

	"fix/qa/internal/proc"
)

// Judged runs the command and refuses a run the runner cut short.
func Judged(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.TimedOut || res.Leftover {
		return res, errors.New("cut short")
	}
	return res, nil
}

// HalfJudged reads one verdict only, so its run is not judged for its callers.
func HalfJudged(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut {
		return res, errors.New("failed")
	}
	return res, nil
}
