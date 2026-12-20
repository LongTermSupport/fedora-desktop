// Package leftverdict is the record of what project_runner_verdict_in_status does not catch:
// forms of the class it leaves out, each with its reason. None is flagged, and each is a
// regression check that the rule has not grown to them unannounced.
package leftverdict

import (
	"errors"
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

// Use keeps the fixtures referenced.
var Use = []any{caught, transcriptLine, startFailure, mapped, signalled}
