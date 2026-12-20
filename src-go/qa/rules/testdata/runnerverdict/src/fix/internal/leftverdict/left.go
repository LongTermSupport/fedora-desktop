// Package leftverdict is the record of what project_runner_verdict_in_status does not catch:
// forms of the class it leaves out, each with its reason. None is flagged, and each is a
// regression check that the rule has not grown to them unannounced.
package leftverdict

import (
	"errors"
	"os/exec"
	"strconv"

	"fix/internal/execx"
)

// checkResult is a caller's own result type.
type checkResult struct {
	output string
	code   int
}

// LEFT-OUT: a status carried in a struct of the caller's own. The rule knows the runners'
// result types; a project type's int field is the caller's own verdict as often as a child's
// status (qa-changed's checkResult.code is its check's verdict), so the rule cannot tell an
// encoding from the caller's honest verdict without flagging every such field.
func caught(err error, leftover bool) checkResult {
	exit, ok := errors.AsType[*execx.ExitError](err)
	if leftover {
		return checkResult{output: "left a process", code: 1}
	}
	if ok {
		return checkResult{code: exit.Code}
	}
	return checkResult{}
}

// LEFT-OUT: a status written as text and parsed by another program (vmtest's RUN-BASH-EXIT
// line, read by Python). The value is a string by then; the reader is in another language.
func transcriptLine(bound bool, rc int) string {
	if bound {
		return "RUN-BASH-EXIT " + strconv.Itoa(124)
	}
	return "RUN-BASH-EXIT " + strconv.Itoa(rc)
}

// LEFT-OUT: a 0 on a branch that names no runner verdict but is one (here: an error that is not
// an exit, a start failure). The condition (!ok of an errors.As) also holds for a nil error,
// where 0 is the child's own success, so judging it from the condition alone would flag the
// clean form too.
func startFailure(err error) int {
	exit, ok := errors.AsType[*execx.ExitError](err)
	if !ok {
		return 0
	}
	return exit.Code
}

// LEFT-OUT: a status held in a map or sent on a channel, whose slot is a container element the
// rule does not follow.
func mapped(err error, bound bool, out chan<- int) map[string]int {
	statuses := map[string]int{}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		statuses["unit"] = exit.Code
	}
	if bound {
		statuses["unit"] = 124
		out <- 124
	}
	return statuses
}

// LEFT-OUT (narrowing): a status computed from the child's signal, -n or 128+n, is how the
// kernel reported the child's end, not a value the runner decided.
func signalled(err error) int {
	exit, ok := errors.AsType[*execx.ExitError](err)
	if ok && exit.Signal != 0 {
		return -int(exit.Signal)
	}
	if ok {
		return exit.Code
	}
	return 0
}

// LEFT-OUT: a verdict written as a computed value, not a constant (consumer-install's stop, issue
// #713's review W6). A computed value is the child's own status as often as a verdict (status =
// other.Code, status = 128 + sig), so the rule judges only constants; this form is referred to
// the owner with the other in-class misses.
func computed(f execx.Foregrounder, stop *execx.SignalError) int {
	exit, err := f.Foreground(execx.Cmd{})
	code := exit.Code
	if err != nil || code == 0 {
		code = stop.ExitCode()
	}
	return code
}

// LEFT-OUT: a status reached through a function value or an interface method, whose callee the
// rule cannot name, so no fact reaches the caller's slot (a fact travels only along a static
// call; this is the form the Doc called "a slot reached only from a function in a package that
// does not import the one holding the status").
func throughValue(statusOf func(error) int, err error, bound bool) int {
	code := statusOf(err)
	if bound {
		code = 124
	}
	return code
}

// LEFT-OUT (narrowing): a 0 written on an exec.ErrWaitDelay branch is the child's own status:
// os/exec returns ErrWaitDelay only when the process exited with a successful status and its
// output was still held open when the WaitDelay expired, so no verdict is written into the
// status (meta-deploy's M7; a leftover shown beside the status is issue #718's question).
func waitDelay(err error) (int, error) {
	if errors.Is(err, exec.ErrWaitDelay) {
		return 0, nil
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		return exit.Code, nil
	}
	return 0, err
}

// exitCode is a command's exit code type, as the kit's term.ExitCode.
type exitCode int

// LEFT-OUT: a status converted to another type (term.ExitCode(exit.Code) at src-go's command
// edges). The rule does not follow a conversion; following it would report src-go's edges in
// internal packages (a start failure as ExitFailure beside the status passed on), which carry no
// hazard by the exit-edge sentence, but which an analysis of that package cannot know as edges,
// because the os.Exit is in the cmd package that imports it.
func converted(f execx.Foregrounder, stopped bool) exitCode {
	exit, err := f.Foreground(execx.Cmd{})
	code := exitCode(exit.Code)
	if err != nil || stopped {
		code = 130
	}
	return code
}

// Use keeps the fixtures referenced.
var Use = []any{caught, transcriptLine, startFailure, mapped, signalled, computed, throughValue, waitDelay, converted}
