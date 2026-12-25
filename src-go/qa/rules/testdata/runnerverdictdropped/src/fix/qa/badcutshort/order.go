package badcutshort

import (
	"context"
	"errors"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// The status answers before the verdicts are asked: exit 1 of a run that left a process behind is
// taken for the command's own "no".
func statusFirst(ctx context.Context, r proc.Runner) (bool, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false, err
	}
	if res.Code == 1 { // want `project_runner_verdict_dropped`
		return false, nil
	}
	if res.TimedOut || res.Leftover {
		return false, errFailed
	}
	return true, nil
}

// The same as a switch on the status, ahead of the verdicts.
func switchFirst(ctx context.Context, r proc.Runner) (bool, error) {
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
	if res.TimedOut || res.Leftover {
		return false, errFailed
	}
	return false, nil
}

// One verdict is asked before the status, the other only after it.
func betweenCases(ctx context.Context, r proc.Runner) string {
	res, err := r.Run(ctx, proc.Cmd{})
	switch {
	case err != nil:
		return "could not start"
	case res.TimedOut:
		return "timed out"
	case res.Code != 0: // want `project_runner_verdict_dropped`
		return "failed"
	case res.Leftover:
		return "left a process"
	}
	return ""
}

// The status is read before the last verdict of one condition.
func inOneCondition(ctx context.Context, r proc.Runner) error {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return err
	}
	if res.TimedOut || res.Code != 0 || res.Leftover { // want `project_runner_verdict_dropped`
		return errFailed
	}
	return nil
}

// The verdicts are asked on one branch and the status is read on the other.
func anotherBranch(ctx context.Context, r proc.Runner, strict bool) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if strict {
		if res.TimedOut || res.Leftover {
			return false
		}
	} else if res.Code != 0 { // want `project_runner_verdict_dropped`
		return false
	}
	return true
}

// The verdicts are read and decide nothing.
func readAndIgnored(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	_ = res.TimedOut
	_ = res.Leftover
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// Both must be true to leave, so a run with one of them goes on.
func bothNeeded(ctx context.Context, r proc.Runner) bool {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return false
	}
	if res.TimedOut && res.Leftover {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// Both verdicts are read and noted, and the run is handed on without them.
func onlyNoted(ctx context.Context, r proc.Runner, note func(string)) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.TimedOut || res.Leftover {
		note("cut short")
	}
	return res, nil
}

// So its caller cannot take the status as judged.
func trustsTheNote(ctx context.Context, r proc.Runner, note func(string)) bool {
	res, err := onlyNoted(ctx, r, note)
	if err != nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// A cut-short run is handed on beside an error that may be nil.
func perhapsAnError(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.TimedOut || res.Leftover {
		return res, save()
	}
	return res, nil
}

func save() error { return nil }

// So its caller cannot take the status as judged.
func trustsPerhaps(ctx context.Context, r proc.Runner) bool {
	res, err := perhapsAnError(ctx, r)
	if err != nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

var lastErr error

// A cut-short run is handed on beside a package's error variable, which may hold nil.
func besideAVariable(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.TimedOut || res.Leftover {
		return res, lastErr
	}
	return res, nil
}

func trustsTheVariable(ctx context.Context, r proc.Runner) bool {
	res, err := besideAVariable(ctx, r)
	if err != nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

var errMaybe = errors.New("cut short")

func forget() { errMaybe = nil }

// The variable starts as an error, and forget may take it away.
func besideOneSetAgain(ctx context.Context, r proc.Runner) (proc.Result, error) {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return res, err
	}
	if res.TimedOut || res.Leftover {
		return res, errMaybe
	}
	return res, nil
}

func trustsOneSetAgain(ctx context.Context, r proc.Runner) bool {
	res, err := besideOneSetAgain(ctx, r)
	if err != nil {
		return false
	}
	return res.Code == 0 // want `project_runner_verdict_dropped`
}

// Both verdicts are known where the status is read, and both are true.
func whereBothAreTrue(ctx context.Context, r proc.Runner) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return -1
	}
	if res.TimedOut && res.Leftover {
		return res.Code // want `project_runner_verdict_dropped`
	}
	return 0
}

// The status is read where the run is known to be cut short.
func onTheWrongSide(ctx context.Context, r proc.Runner) int {
	res, err := r.Run(ctx, proc.Cmd{})
	if err != nil {
		return -1
	}
	if res.TimedOut || res.Leftover {
		return res.Code // want `project_runner_verdict_dropped`
	}
	return 0
}
