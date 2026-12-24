// Package goodverdict carries the runner's verdicts beside the child's status: none is flagged.
package goodverdict

import (
	"context"
	"errors"
	"fmt"

	"fix/qa/internal/proc"
)

// errLeftover is the runner's verdict as an error of its own.
var errLeftover = errors.New("left a process running")

// runCmd leaves the status alone; the caller judges Leftover first.
func runCmd(ctx context.Context, r proc.Runner, c proc.Cmd) (proc.Result, error) {
	res, err := r.Run(ctx, c)
	if err != nil {
		return proc.Result{}, fmt.Errorf("cannot run %s: %w", c.Argv[0], err)
	}
	return res, nil
}

// judge reads the verdicts before the status, and the status by the tool's exact meanings.
func judge(res proc.Result) error {
	switch {
	case res.Leftover:
		return errLeftover
	case res.TimedOut:
		return errors.New("timed out")
	case res.Code != 0 && res.Code != 1:
		return fmt.Errorf("semgrep failed (rc=%d)", res.Code)
	}
	return nil
}

// verdict is a status and the runner's verdict, apart.
type verdict struct {
	code     int
	leftover bool
}

// carried returns both, the status untouched.
func carried(res proc.Result) verdict {
	return verdict{code: res.Code, leftover: res.Leftover}
}

// emptyResult hands on the zero result with an error, which no caller reads.
func emptyResult(err error) (proc.Result, error) {
	return proc.Result{}, err
}

// Use keeps the fixtures referenced.
var Use = []any{runCmd, judge, carried, emptyResult}
