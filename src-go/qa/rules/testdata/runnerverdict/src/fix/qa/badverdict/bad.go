// Package badverdict writes the runner's verdicts into the child's status, the ways issue #713
// found and the ways round it.
package badverdict

import (
	"context"

	"fix/internal/execx"
	"fix/qa/internal/proc"
)

const abnormal = 2

// runCmd is the originating instance (qa/changed/run.go): a leftover process became Code 1,
// which semgrep's reader took for "findings", and a clean report passed.
func runCmd(ctx context.Context, r proc.Runner, c proc.Cmd) (proc.Result, error) {
	res, err := r.Run(ctx, c)
	if err != nil {
		return proc.Result{}, err
	}
	if res.Leftover && res.Code == 0 {
		res.Code = 1 // want `the runner's exit status rewritten outside the runner \(project_runner_verdict_in_status\)`
	}
	return res, nil
}

// bumped marks a timeout by adding to the status.
func bumped(res proc.Result) proc.Result {
	if res.TimedOut {
		res.Code += 124 // want `the runner's exit status rewritten outside the runner`
	}
	return res
}

// incremented marks a leftover by one.
func incremented(res *proc.Result) {
	if res.Leftover {
		res.Code++ // want `the runner's exit status rewritten outside the runner`
	}
}

// built hands on a result it made with a status the runner decided.
func built(res proc.Result) proc.Result {
	if res.TimedOut {
		return proc.Result{Stdout: res.Stdout, Code: 124} // want `an exit status set on the runner's result outside the runner`
	}
	return res
}

// localCode keeps the status in a local and overwrites it for a timeout.
func localCode(res proc.Result) int {
	code := res.Code
	if res.TimedOut {
		code = 124 // want `124, a value the runner decided, written where a child's exit status is held`
	}
	return code
}

// leftoverPasses returns the child's status, or a success for a leftover process.
func leftoverPasses(res proc.Result) int {
	if res.Leftover {
		return 0 // want `0, a success no child reported, written for a run the runner judged`
	}
	return res.Code
}

// judged reads a killed command's -1 as below semgrep's abnormal threshold (findings 9, 10).
func judged(res proc.Result) bool {
	return res.Code >= abnormal // want `an exit status compared by order, where the runner's -1 for a killed command reads as one of the tool's own statuses`
}

// judgedLocal is judged through a local.
func judgedLocal(res proc.Result) bool {
	c := res.Code
	return 0 < c // want `an exit status compared by order`
}

// foregroundStopped rewrites a foreground command's status, execx.Exit's Code, outside execx
// (the second review's N2).
func foregroundStopped(f execx.Foregrounder, stopped bool) execx.Exit {
	exit, err := f.Foreground(execx.Cmd{})
	if err != nil || stopped {
		exit.Code = 130 // want `the runner's exit status rewritten outside the runner`
	}
	return exit
}

// waitBounded rewrites a started command's status, execx.ExitStatus's Code, outside execx.
func waitBounded(s execx.Started, bound bool) (execx.ExitStatus, error) {
	status, err := s.Wait()
	if bound {
		status.Code = 124 // want `the runner's exit status rewritten outside the runner`
	}
	return status, err
}

// builtExit hands on an Exit it made with a status the runner decided.
func builtExit(stopped bool) execx.Exit {
	if stopped {
		return execx.Exit{Code: 130} // want `an exit status set on the runner's result outside the runner`
	}
	return execx.Exit{}
}

// Use keeps the fixtures referenced.
var Use = []any{runCmd, bumped, incremented, built, localCode, leftoverPasses, judged, judgedLocal, foregroundStopped, waitBounded, builtExit}
