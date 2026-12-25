// Package goodcutshort asks the kit's Result whether the run was cut short, and leaves when it
// was, before the status is read.
package goodcutshort

import (
	"context"
	"errors"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

var errFailed = errors.New("failed")

// Asked in the if statement itself.
func guarded(ctx context.Context, r proc.Runner) error {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return err
	}
	if err := res.CutShort(); err != nil {
		return fmt.Errorf("tool: %w", err)
	}
	if res.Code != 0 {
		return errFailed
	}
	return nil
}

// Asked in the statement right before.
func guardedByAVariable(ctx context.Context, r proc.Runner) (int, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return 0, err
	}
	err = res.CutShort()
	if err != nil {
		return 0, err
	}
	return res.Code, nil
}

// One of several reasons to leave, the status the last of them.
func oneOfSeveral(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.CutShort() != nil || res.Code != 0 {
		return false
	}
	return res.Stdout != ""
}

// All in one condition.
func allAtOnce(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	return err == nil && res.CutShort() == nil && res.Code == 0
}

// A loop's own condition asks about each turn's run.
func loopCondition(ctx context.Context, r proc.Runner) int {
	total := 0
	res, err := r.Run(ctx, proc.Cmd{})
	for ; err == nil && res.CutShort() == nil; res, err = r.Run(ctx, proc.Cmd{}) {
		total += res.Code
	}
	return total
}

// The status is read where the run was not cut short.
func inTheElse(ctx context.Context, r proc.Runner) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return -1
	}
	if nil != res.CutShort() {
		return -1
	} else {
		return res.Code
	}
}

// Cases tried in order: the later ones, and what follows the switch.
func cases(ctx context.Context, r proc.Runner) (bool, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	switch {
	case err != nil:
		return false, err
	case res.CutShort() != nil:
		return false, errFailed
	case res.Code > 1:
		return false, errFailed
	}
	return res.Code == 0, nil
}

// Each turn of the loop asks about the run it reads.
func eachTurn(ctx context.Context, r proc.Runner, n int) int {
	res, err := r.Run(ctx, proc.Cmd{})
	total := 0
	for range n {
		if err != nil || res.CutShort() != nil {
			return -1
		}
		total += res.Code
		res, err = r.Run(ctx, proc.Cmd{})
	}
	return total
}

// A turn whose run was cut short is passed over.
func passedOver(ctx context.Context, r proc.Runner, n int) int {
	failed := 0
	for range n {
		res, err := r.Run(ctx, proc.Cmd{})
		if err != nil {
			continue
		}
		if err := res.CutShort(); err != nil {
			continue
		}
		if res.Code != 0 {
			failed++
		}
	}
	return failed
}

// The two verdicts of the kit's Result, read as before.
func bothVerdicts(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut || res.Leftover {
		return false
	}
	return res.Code == 0
}

// judged hands the run on only when it was not cut short.
func judged(ctx context.Context, r proc.Runner) (proc.Result, error) { // want judged:"judgesRun"
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if err := res.CutShort(); err != nil {
		return res, err
	}
	return res, nil
}

// withItsAnswer hands the run on with the answer beside it.
func withItsAnswer(ctx context.Context, r proc.Runner) (proc.Result, error) { // want withItsAnswer:"judgesRun"
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	return res, res.CutShort()
}

// Their callers read the status alone.
func callers(ctx context.Context, r proc.Runner) bool {
	one, err := judged(ctx, r)
	if err != nil {
		return false
	}
	two, err := withItsAnswer(ctx, r)
	if err != nil {
		return false
	}
	return one.Code == 0 && two.Code == 0
}
