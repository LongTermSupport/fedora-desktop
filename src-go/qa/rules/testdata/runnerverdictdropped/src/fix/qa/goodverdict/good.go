// Package goodverdict reads both runner verdicts, or hands the run on whole.
package goodverdict

import (
	"context"
	"errors"

	"fix/qa/internal/proc"
	"fix/qa/runwrap"
)

var errCut = errors.New("the run was cut short")

// Both verdicts are a failure of the command before the code is read.
func vuln(ctx context.Context, r proc.Runner) error {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return err
	}
	if res.TimedOut || res.Leftover {
		return errCut
	}
	if res.Code != 0 {
		return errors.New("failed")
	}
	return nil
}

// Handed on whole: the caller that reads the code is judged where it reads it.
func goRun(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return proc.Result{}, err
	}
	return res, nil
}

// Accepted today: a verdict read and thrown away counts as read. The rule asks that each verdict
// is read before the code, not what is done with it.
func readAndThrownAway(ctx context.Context, r proc.Runner) (int, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return 0, err
	}
	_ = res.TimedOut
	_ = res.Leftover
	return res.Code, nil
}

// The code written, not read, is no reading of a run.
func built() proc.Result {
	var res proc.Result
	res.Code = 2
	return res
}

// runTool judges its run: a cut-short run is its error, and the Result goes back whole.
func runTool(ctx context.Context, r proc.Runner) (proc.Result, error) { // want runTool:"judgesRun"
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.TimedOut {
		return res, errCut
	}
	if res.Leftover {
		return res, errCut
	}
	return res, nil
}

// One variable for two runs, each judged before its code is read.
func reusedJudged(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut || res.Leftover {
		return false
	}
	first := res.Code
	res, err = r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut || res.Leftover {
		return false
	}
	return first == 0 && res.Code == 0
}

// Each turn of the loop judges the run it reads, the first and every later one.
func loopTurnJudged(ctx context.Context, r proc.Runner, n int) int {
	res, err := r.Run(ctx, proc.Cmd{})
	total := 0
	for range n {
		if err != nil || res.TimedOut || res.Leftover {
			return -1
		}
		total += res.Code
		res, err = r.Run(ctx, proc.Cmd{})
	}
	return total
}

// A for statement's post clause runs after the body: its run is judged by the condition before
// the next turn's read.
func forPostJudged(ctx context.Context, r proc.Runner) (int, error) {
	total := 0
	res, err := r.Run(ctx, proc.Cmd{})
	for ; err == nil && !res.TimedOut && !res.Leftover; res, err = r.Run(ctx, proc.Cmd{}) {
		total += res.Code
	}
	return total, err
}

// A caller of a judging function reads the code alone.
func syntax(ctx context.Context, r proc.Runner) (bool, error) {
	res, err := runTool(ctx, r)
	if err != nil {
		return false, err
	}
	return res.Code == 0, nil
}

// The same across a package: the judging function's fact reaches its callers.
func viaPackage(ctx context.Context, r proc.Runner) (bool, error) {
	res, err := runwrap.Judged(ctx, r)
	if err != nil {
		return false, err
	}
	return res.Code == 0, nil
}

// Output read without the code is not this rule's: no status is judged.
func output(ctx context.Context, r proc.Runner) string {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return ""
	}
	return res.Stdout
}
