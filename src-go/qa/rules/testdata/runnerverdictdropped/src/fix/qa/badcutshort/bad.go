// Package badcutshort reads a run of the kit's runner by its status, though nothing acted on
// CutShort before.
package badcutshort

import (
	"context"
	"errors"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

var errFailed = errors.New("failed")

// The kit's Result is judged as this module's own: no verdict, no CutShort.
func neither(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	return err == nil && res.Code == 0 // want `project_runner_verdict_dropped`
}

// One verdict of the kit's Result only.
func timedOutOnly(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The answer is thrown away.
func thrownAway(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	_ = res.CutShort()
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The answer is about another run.
func anotherRun(ctx context.Context, r proc.Runner) bool {
	first, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	second, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if err := first.CutShort(); err != nil {
		return false
	}
	return second.Code == 0 // want `project_runner_verdict_dropped`
}

// One variable for two runs: the first run's answer says nothing of the second.
func reused(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.CutShort() != nil {
		return false
	}
	res, err = r.Run(ctx, proc.Cmd{})
	return err == nil && res.Code == 0 // want `project_runner_verdict_dropped`
}

// The error is kept for the failure's text, and success acts without it.
func ignoredWhereSuccessActs(ctx context.Context, r proc.Runner) error {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return err
	}
	cut := res.CutShort()
	if res.Code == 0 { // want `project_runner_verdict_dropped`
		return nil
	}
	return errors.Join(errFailed, cut)
}

// The error is printed, and the run goes on to its status.
func printedOnly(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if err := res.CutShort(); err != nil {
		fmt.Println(err)
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The status is read before the answer.
func tooLate(ctx context.Context, r proc.Runner) error {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return err
	}
	if res.Code == 0 { // want `project_runner_verdict_dropped`
		return nil
	}
	if err := res.CutShort(); err != nil {
		return err
	}
	return errFailed
}

// A run cut short is let through unless another condition holds too.
func onlyWhenStrict(ctx context.Context, r proc.Runner, strict bool) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if err := res.CutShort(); err != nil && strict {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The guard is inside a block the status is not in.
func guardedInABranch(ctx context.Context, r proc.Runner, strict bool) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if strict {
		if err := res.CutShort(); err != nil {
			return false
		}
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The test is the wrong way round.
func reversed(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if res.CutShort() == nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The status of a run that was cut short is handed on as the command's own.
func statusOfACutRun(ctx context.Context, r proc.Runner) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return -1
	}
	if err := res.CutShort(); err != nil {
		return res.Code // want `project_runner_verdict_dropped`
	}
	return 0
}

// The variable holds another error by the time it is tested.
func overwritten(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	err = res.CutShort()
	err = ctx.Err()
	if err != nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// Each turn's later run is read on the same turn, before anything asked about it.
func laterInTheTurn(ctx context.Context, r proc.Runner, n int) int {
	res, err := r.Run(ctx, proc.Cmd{})
	total := 0
	for range n {
		if err != nil || res.CutShort() != nil {
			return -1
		}
		total += res.Code
		res, err = r.Run(ctx, proc.Cmd{})
		total += res.Code // want `project_runner_verdict_dropped`
	}
	return total
}

// A case that does not leave the function hides the answer from what follows the switch.
func switchLetsThrough(ctx context.Context, r proc.Runner, quiet bool) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	switch {
	case quiet:
		fmt.Println("quiet")
	case err != nil:
		return false
	case res.CutShort() != nil:
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// A break leaves the switch, not the function.
func switchBreaks(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	switch {
	case err != nil:
		return false
	case res.CutShort() != nil:
		break
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// It asks, but hands a run that was cut short on with no error, so it is no judge.
func handsOnSilently(ctx context.Context, r proc.Runner, strict bool) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if !strict {
		return res, nil
	}
	return res, res.CutShort()
}

// So its caller must ask.
func trustsIt(ctx context.Context, r proc.Runner) bool {
	res, err := handsOnSilently(ctx, r, false)
	return err == nil && res.Code == 0 // want `project_runner_verdict_dropped`
}

// The inner loop reads later runs that the question before it never saw.
func innerLoop(ctx context.Context, r proc.Runner, n int) int {
	res, err := r.Run(ctx, proc.Cmd{})
	total := 0
	for range n {
		if err != nil || res.CutShort() != nil {
			return -1
		}
		for range n {
			total += res.Code // want `project_runner_verdict_dropped`
			res, err = r.Run(ctx, proc.Cmd{})
		}
	}
	return total
}

// A case that falls through brings a run that was cut short to the next one.
func fallsThrough(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	switch {
	case err != nil:
		return false
	case res.CutShort() != nil:
		fallthrough
	case res.Stdout == "":
		return res.Code == 0 // want `project_runner_verdict_dropped`
	}
	return false
}

// A jump passes the question.
func jumps(ctx context.Context, r proc.Runner, quick bool) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if quick {
		goto read
	}
	if res.CutShort() != nil {
		return false
	}
read:
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// The else is reached when either side of && was false, so perhaps without the question.
func eitherSide(ctx context.Context, r proc.Runner, strict bool) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if strict && res.CutShort() != nil {
		return true
	} else {
		return res.Code == 0 // want `project_runner_verdict_dropped`
	}
}

// Functions that ask, and still hand some run on without its answer: a bare return, and an error
// that may be nil.
func bareReturn(ctx context.Context, r proc.Runner, strict bool) (res proc.Result, err error) {
	res, err = r.Run(ctx, proc.Cmd{})
	if err != nil || !strict {
		return
	}
	return res, res.CutShort()
}

func errorMayBeNil(ctx context.Context, r proc.Runner, strict bool) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if !strict {
		return res, err
	}
	return res, res.CutShort()
}

func trustsThem(ctx context.Context, r proc.Runner) bool {
	one, err := bareReturn(ctx, r, false)
	if err != nil {
		return false
	}
	two, err := errorMayBeNil(ctx, r, false)
	if err != nil {
		return false
	}
	return one.Code == 0 && // want `project_runner_verdict_dropped`
		two.Code == 0 // want `project_runner_verdict_dropped`
}

// Another type's CutShort says nothing of a run.
type other struct{}

func (other) CutShort() error { return nil }

func anotherType(ctx context.Context, r proc.Runner, o other) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if err := o.CutShort(); err != nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}
