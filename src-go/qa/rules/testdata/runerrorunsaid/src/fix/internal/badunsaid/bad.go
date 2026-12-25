// Package badunsaid has runs whose error is unsaid where a path ends in an answer.
package badunsaid

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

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

func isFine(_ error) bool { return true }

// kindByNameOnly trusts a function that is named as a kind test and asks nothing.
func (e env) kindByNameOnly(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		if isFine(err) {
			return "", nil
		}
		return "", err
	}
	return string(res.Stdout), nil
}

// warn is named as a writer, and shows nothing in a normal run.
func (l quietLog) warn(text string) { l.debug(text) }

func (e env) warnsQuietly(ctx context.Context, l quietLog) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		l.warn("a did not work: " + err.Error())
	}
	return string(res.Stdout)
}

// parameterNamedF gives the error to a function nobody can look into here.
func (e env) parameterNamedF(ctx context.Context, f func(error)) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		f(err)
	}
	return string(res.Stdout)
}

func mentions(err error) string {
	if err != nil {
		return "a did not work"
	}
	return ""
}

// helperDrops keeps what a function that only asks whether there is an error made of it.
func (e env) helperDrops(ctx context.Context) (string, string) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	return string(res.Stdout), mentions(err)
}

func reasonOf(err error) string { return "a did not work: " + err.Error() }

// helperResultDropped keeps a reason that holds the error, and shows it to nobody.
func (e env) helperResultDropped(ctx context.Context) (string, int) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	size := 0
	if err != nil {
		reason := reasonOf(err)
		size = len(reason)
	}
	return string(res.Stdout), size
}

// onlyWhether answers with whether there was an error, and not with the error.
func (e env) onlyWhether(ctx context.Context) bool {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	return err == nil
}

// writtenAside writes the error into a text that goes nowhere.
func (e env) writtenAside(ctx context.Context) string {
	var aside strings.Builder
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		fmt.Fprintf(&aside, "a did not work: %v", err)
	}
	return string(res.Stdout)
}

func addTo(b *strings.Builder, err error) { fmt.Fprintf(b, "a did not work: %v", err) }

// addedAside has a helper write the error into a text that goes nowhere.
func (e env) addedAside(ctx context.Context) string {
	var aside strings.Builder
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		addTo(&aside, err)
	}
	return string(res.Stdout)
}

func endedQuietly(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return ""
	}
	return err.Error()
}

// contextHides has a helper that gives nothing back when the context ended.
func (e env) contextHides(ctx context.Context) (string, string) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		return "", endedQuietly(ctx, err)
	}
	return string(res.Stdout), ""
}

func detail(out string, err error) string {
	if out != "" {
		return out
	}
	return err.Error()
}

// outputInstead says the command's words where it has some, and the error only where it has none.
func (e env) outputInstead(ctx context.Context) string {
	text, err := execx.Combined(ctx, e.r, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		warnf("a did not work: %s", detail(text, err))
	}
	return text
}

type ending struct{ err error }

func endingOf(err error) ending { return ending{err} }

func (e ending) ok() bool { return e.err == nil }

func (ending) fine() bool { return true }

// recordHalfAsked asks the record, and answers as if every end were a success.
func (e env) recordHalfAsked(ctx context.Context) (string, bool) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	end := endingOf(err)
	if end.ok() {
		return string(res.Stdout), true
	}
	return "", true
}

// recordAskedNothing trusts a method that does not look at the record.
func (e env) recordAskedNothing(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	end := endingOf(err)
	if end.fine() {
		return string(res.Stdout), nil
	}
	return "", end.err
}

func count(ok bool) { fmt.Println(btoi(ok)) }

// asksAndForgets tests the kind, and answers without it.
func asksAndForgets(err error) bool {
	count(errors.Is(err, os.ErrNotExist))
	return true
}

// kindForgotten trusts a function whose kind test decides nothing.
func (e env) kindForgotten(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		if asksAndForgets(err) {
			return "", nil
		}
		return "", err
	}
	return string(res.Stdout), nil
}

func (e ending) counted() bool {
	count(ignoresIt(e.err, nil))
	return true
}

// recordForgotten trusts a method that reads the record, and answers without it.
func (e env) recordForgotten(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	end := endingOf(err)
	if end.counted() {
		return string(res.Stdout), nil
	}
	return "", end.err
}

var pile strings.Builder

// piledUp writes the error into the package's own text, which nothing here shows.
func (e env) piledUp(ctx context.Context) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		fmt.Fprintf(&pile, "a did not work: %v", err)
	}
	return string(res.Stdout)
}

type page struct{ text strings.Builder }

// ownPage writes the error into a field of its own record, which goes nowhere.
func (e env) ownPage(ctx context.Context) string {
	var own page
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil {
		fmt.Fprintf(&own.text, "a did not work: %v", err)
	}
	return string(res.Stdout)
}

// anyEnd takes every exit error for the command's own exit, one killed by a signal too.
func (e env) anyEnd(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	var exit *execx.ExitError
	if err != nil && !errors.As(err, &exit) {
		return "", err
	}
	return string(res.Stdout), nil
}

func ended(err error) bool {
	_, ok := errors.AsType[*execx.ExitError](err)
	return ok
}

// anyEndInHelper asks the same through a function of the package.
func (e env) anyEndInHelper(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if err != nil && !ended(err) {
		return "", err
	}
	return string(res.Stdout), nil
}

// signalOnlyLogged reads the signal, and settles nothing by it.
func (e env) signalOnlyLogged(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	exit, ok := errors.AsType[*execx.ExitError](err)
	if err != nil && !ok {
		return "", err
	}
	if ok {
		fmt.Fprintln(os.Stderr, "signal", exit.Signal)
	}
	return string(res.Stdout), nil
}

// exitedDropped asks how the command ended and throws the answer away.
func (e env) exitedDropped(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	execx.ExitedNonZero(err)
	if _, ok := errors.AsType[*execx.ExitError](err); err != nil && !ok {
		return "", err
	}
	return string(res.Stdout), nil
}

// exitedOfAnother asks how another command ended.
func (e env) exitedOfAnother(ctx context.Context, before error) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	var exit *execx.ExitError
	if errors.As(err, &exit) {
		if execx.ExitedNonZero(before) {
			return "", nil
		}
		return string(res.Stdout), nil
	}
	return string(res.Stdout), err
}

// signalOfAnother reads the signal of another command's exit.
func (e env) signalOfAnother(ctx context.Context, before *execx.ExitError) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if ended(err) && before.Signal == 0 {
		return string(res.Stdout), nil
	}
	return string(res.Stdout), err
}

// codeNotZero is true of a killed command too: its code is -1.
func (e env) codeNotZero(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Code != 0 {
		return false, nil
	}
	return err == nil, err
}

// exitOf gives the exit error, whatever ended the command.
func exitOf(err error) *execx.ExitError {
	exit, ok := errors.AsType[*execx.ExitError](err)
	if !ok {
		return nil
	}
	return exit
}

// anyEndGiven takes the exit error a helper gives for the command's own exit.
func (e env) anyEndGiven(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	if exit := exitOf(err); err != nil && exit == nil {
		return "", err
	}
	return string(res.Stdout), nil
}

// foreground answers for a command that never started as for one that failed.
func foreground(f execx.Foregrounder) bool {
	exit, err := f.Foreground(execx.Cmd{Name: "a"}) // want `project_run_error_unsaid`
	return err == nil && exit.Code == 0
}

func warnf(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
