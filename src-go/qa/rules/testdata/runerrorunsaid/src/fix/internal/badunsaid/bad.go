// Package badunsaid has runs whose error is unsaid where a path ends in an answer.
package badunsaid

import (
	"context"
	"errors"
	"fmt"
	"os"

	"fix/execx"
)

type env struct{ r execx.Runner }

// neverTested reads the output on the path where the error is set.
func (e env) neverTested(ctx context.Context) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if len(res.Stdout) == 0 && err == nil {
		return "empty"
	}
	return string(res.Stdout)
}

// foldedToFalse tests the error and answers as if the command had said no.
func (e env) foldedToFalse(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		return false, nil
	}
	return true, nil
}

// oneKindNamed names one kind; every other error falls through to the answer.
func (e env) oneKindNamed(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(res.Stdout), nil
}

func ignoresIt(_ error, out []byte) bool { return len(out) == 0 }

// helperIgnores trusts a helper that does not look at the error it is given.
func (e env) helperIgnores(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if ignoresIt(err, res.Stdout) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

// contextOnly asks the context alone: a run that failed for another reason reaches the answer.
func (e env) contextOnly(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	ok := err == nil
	return string(res.Stdout[:len(res.Stdout)-btoi(ok)]), nil
}

func btoi(ok bool) int {
	if ok {
		return 1
	}
	return 0
}

func describe(_ error) string { return "something" }

// keptResultIgnores keeps what a function that ignores the error says.
func (e env) keptResultIgnores(ctx context.Context) string {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	text := describe(err)
	return text
}

// statedThenSuccess states a failure without its error and then answers with success.
func (e env) statedThenSuccess(ctx context.Context) bool {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		warnf("a did not work")
		return true
	}
	return true
}

// reasonAsText hands the failure back as a text no caller has to test.
func (e env) reasonAsText(ctx context.Context) (string, string) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		return "", "no answer"
	}
	return string(res.Stdout), ""
}

type quietLog struct{ on bool }

func (l quietLog) debug(text string) {
	if l.on {
		fmt.Fprintln(os.Stderr, text)
	}
}

// debugOnly sends the error only where a normal run shows nothing.
func (e env) debugOnly(ctx context.Context, l quietLog) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		l.debug("a did not work: " + err.Error())
		return ""
	}
	return string(res.Stdout)
}

// failedThenSecond drops the first source's failure when the second one answers.
func (e env) failedThenSecond(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err == nil {
		return string(res.Stdout), nil
	}
	second, err := e.r.Run(ctx, execx.Cmd{Name: "b"})
	if err != nil {
		return "", err
	}
	return string(second.Stdout), nil
}

// wrappedThenDropped gives the error more words, which only a debug log sees.
func (e env) wrappedThenDropped(ctx context.Context, l quietLog) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		err = fmt.Errorf("a did not work: %w", err)
		l.debug(err.Error())
	}
	return string(res.Stdout)
}

// combinedRead reads the text of a combined run on the path where its error is set.
func (e env) combinedRead(ctx context.Context) string {
	text, err := execx.Combined(ctx, e.r, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil && text == "" {
		return "empty"
	}
	return text
}

// codeRead answers with the exit status, whatever the error beside it is.
func (e env) codeRead(ctx context.Context) int {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		return res.ExitCode
	}
	return 0
}

// keptOnOnePath copies the error only on one path, and returns the copy on both.
func (e env) keptOnOnePath(ctx context.Context, loud bool) (string, error) {
	var kept error
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil && loud {
		kept = err
	}
	return string(res.Stdout), kept
}

// listedOnOnePath puts the error in the list only on one path.
func (e env) listedOnOnePath(ctx context.Context, loud bool) []error {
	var failed []error
	for _, name := range []string{"a", "b"} {
		_, err := e.r.Run(ctx, execx.Cmd{Name: name}) // want `project_run_error_unsaid`
		if err != nil && loud {
			failed = append(failed, err)
		}
	}
	return failed
}

// reasonsDropped keeps each failure's text, and drops them all when the last source answers.
func (e env) reasonsDropped(ctx context.Context) (string, bool) {
	var reasons []string
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err == nil {
		return string(res.Stdout), true
	}
	reasons = append(reasons, "a: "+err.Error())
	res, err = e.r.Run(ctx, execx.Cmd{Name: "b"})
	if err == nil {
		return string(res.Stdout), true
	}
	reasons = append(reasons, "b: "+err.Error())
	warnf("neither worked: %v", reasons)
	return "", false
}

func warnf(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
