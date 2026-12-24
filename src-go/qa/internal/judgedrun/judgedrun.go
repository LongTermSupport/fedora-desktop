// Package judgedrun runs a command through the qa runner and refuses a run the runner cut short.
//
// The runner keeps two verdicts beside the exit status: TimedOut (the bound ended the command)
// and Leftover (the command exited but a process it started held its output open, so the
// runner killed it). Either is a failure of the command whatever its Code (issue #718): a git
// that answered 1 before its leftover was killed said nothing. Run is for a caller that reads
// the exit status only of a run that ended on its own.
package judgedrun

import (
	"context"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
)

// CutShortError is a run the runner cut short. Its message is the verdict alone; the caller
// names the command, as it does for a command that could not start.
type CutShortError struct {
	Result proc.Result
}

func (e *CutShortError) Error() string {
	if e.Result.TimedOut {
		return "did not finish within its bound"
	}
	return "left a process holding its output open"
}

// Run runs cmd. A command that could not start is the runner's error, returned as it is; a run
// the runner cut short is a *CutShortError beside its Result; any other run is its Result.
func Run(ctx context.Context, runner proc.Runner, cmd proc.Cmd) (proc.Result, error) {
	res, err := runner.Run(ctx, cmd)
	if err != nil {
		return res, err
	}
	if res.TimedOut || res.Leftover {
		return res, &CutShortError{Result: res}
	}
	return res, nil
}
