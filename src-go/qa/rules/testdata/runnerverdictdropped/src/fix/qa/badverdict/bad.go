// Package badverdict reads a run's exit status without the runner's verdicts.
package badverdict

import (
	"context"
	"errors"
	"fmt"

	"fix/qa/internal/proc"
	"fix/qa/runwrap"
)

var errFailed = errors.New("failed")

// Neither verdict: a leftover run with code 0 passes.
func vuln(ctx context.Context, r proc.Runner) error {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return err
	}
	if res.Code != 0 { // want `project_runner_verdict_dropped`
		return errFailed
	}
	return nil
}

// Both verdicts are read and thrown away, so nothing stops a cut-short run before its code.
func readAndThrownAway(ctx context.Context, r proc.Runner) (int, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return 0, err
	}
	_ = res.TimedOut
	_ = res.Leftover
	return res.Code, nil // want `project_runner_verdict_dropped`
}

// Passed to a call that does not judge it, then read by its code here.
func printedThenRead(ctx context.Context, r proc.Runner) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return -1
	}
	fmt.Println(res)
	return res.Code // want `project_runner_verdict_dropped`
}

// A helper of this package that reads both verdicts of a result it did not run is no judge the rule
// knows, so the code read after it is reported.
func judgedByAHelper(ctx context.Context, r proc.Runner) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || cut(res) {
		return -1
	}
	return res.Code // want `project_runner_verdict_dropped`
}

func cut(res proc.Result) bool { return res.TimedOut || res.Leftover }

// A read in a loop also reads, on the loop's next turn, what the loop's later run assigned.
func loopTurn(ctx context.Context, r proc.Runner, n int) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut || res.Leftover {
		return -1
	}
	total := 0
	for range n {
		total += res.Code // want `project_runner_verdict_dropped`
		res, err = r.Run(ctx, proc.Cmd{})
		if err != nil {
			return -1
		}
	}
	return total
}

// The post clause's run reaches the body's read on the next turn, and nothing judges it.
func forPostUnjudged(ctx context.Context, r proc.Runner) (int, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut || res.Leftover {
		return 0, err
	}
	total := 0
	for i := 0; err == nil && i < 3; res, err = r.Run(ctx, proc.Cmd{}) {
		total += res.Code // want `project_runner_verdict_dropped`
		i++
	}
	return total, err
}

// Its own Code read decides here, before the Result goes back to the caller.
func readThenReturned(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.Code != 0 { // want `project_runner_verdict_dropped`
		return res, errors.New("failed")
	}
	return res, nil
}

// An embedded Result's Code, promoted to the outer value.
type step struct{ proc.Result }

func promoted(ctx context.Context, r proc.Runner) int {
	var s step
	var err error
	s.Result, err = r.Run(ctx, proc.Cmd{})
	if err != nil {
		return -1
	}
	return s.Code // want `project_runner_verdict_dropped`
}

// One variable for two runs: the first run's verdicts say nothing of the second.
func reused(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil || res.TimedOut || res.Leftover {
		return false
	}
	res, err = r.Run(ctx, proc.Cmd{})
	return err == nil && res.Code == 0 // want `project_runner_verdict_dropped`
}

// TimedOut only: a leftover run is still read by its code.
func timedOutOnly(ctx context.Context, r proc.Runner) (string, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return "", err
	}
	if res.TimedOut || res.Code != 0 { // want `project_runner_verdict_dropped`
		return "", errFailed
	}
	return res.Stdout, nil
}

// Leftover only: a timed-out run is read by its code.
func leftoverOnly(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if res.Leftover {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// A switch on the code: code 1 is a verdict ("not an ancestor").
func isAncestor(ctx context.Context, r proc.Runner) (bool, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false, err
	}
	switch res.Code { // want `project_runner_verdict_dropped`
	case 0:
		return true, nil
	case 1:
		return false, nil
	}
	return false, errFailed
}

func run(ctx context.Context, r proc.Runner) proc.Result {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return proc.Result{Code: -1}
	}
	return res
}

// The code read off a call: its verdicts cannot be read at all.
func codeOfCall(ctx context.Context, r proc.Runner) int {
	return run(ctx, r).Code // want `project_runner_verdict_dropped`
}

type session struct{ last proc.Result }

// The code read off a struct field that holds the run.
func (s *session) failed() bool {
	return s.last.Code != 0 // want `project_runner_verdict_dropped`
}

// A caller of a function that reads one verdict only must read them itself.
func halfJudged(ctx context.Context, r proc.Runner) bool {
	res, err := runwrap.HalfJudged(ctx, r)
	return err == nil && res.Code == 0 // want `project_runner_verdict_dropped`
}

// A closure that reads the code is judged with its function.
func closure(ctx context.Context, r proc.Runner) func() bool {
	return func() bool {
		res, err := r.Run(ctx, proc.Cmd{})
		return err == nil && res.Code == 0 // want `project_runner_verdict_dropped`
	}
}
