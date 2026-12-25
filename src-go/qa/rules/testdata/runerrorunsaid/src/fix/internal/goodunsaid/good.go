// Package goodunsaid has runs whose error is returned, tested for its kind, or said.
package goodunsaid

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"fix/execx"
)

type env struct{ r execx.Runner }

func (e env) returned(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

func (e env) wrapped(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		return "", fmt.Errorf("a: %w", err)
	}
	return string(res.Stdout), nil
}

// wrappedInPlace gives the error more words under its own name, then returns it.
func (e env) wrappedInPlace(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		err = fmt.Errorf("a: %w", err)
		return "", err
	}
	return string(res.Stdout), nil
}

// retried runs the same command again, and returns the last run's error.
func (e env) retried(ctx context.Context) (string, error) {
	var last error
	for range 3 {
		res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
		if err == nil {
			return string(res.Stdout), nil
		}
		last = err
	}
	return "", last
}

// retriedInPlace runs the same command again into the same variable.
func (e env) retriedInPlace(ctx context.Context) (string, error) {
	var res execx.Result
	var err error
	for range 3 {
		res, err = e.r.Run(ctx, execx.Cmd{Name: "a"})
		if err == nil {
			break
		}
	}
	return string(res.Stdout), err
}

// bareReturn gives the error back as its named result.
func (e env) bareReturn(ctx context.Context) (res execx.Result, err error) {
	res, err = e.r.Run(ctx, execx.Cmd{Name: "a"})
	return
}

// kindThenRest names one kind and returns every other error.
func (e env) kindThenRest(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if execx.ExitedNonZero(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// quietNo tests the kind of the error it is given.
func quietNo(err error) bool {
	exit, ok := errors.AsType[*execx.ExitError](err)
	return ok && exit.Code == 1
}

func absent(err error) bool { return errors.Is(err, os.ErrNotExist) }

func (e env) helperTests(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		if quietNo(err) || absent(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// saidThenFalse says the error and hands back a value that is not a success.
func (e env) saidThenFalse(ctx context.Context) bool {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		warnf("a did not work: %v", err)
		return false
	}
	return true
}

// contextFirst ends in a failure when the context ended, and still judges the run's error.
func (e env) contextFirst(ctx context.Context) (string, bool) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if ctx.Err() != nil {
		return "", false
	}
	if err != nil {
		warnf("a did not work: %v", err)
		return "", false
	}
	return string(res.Stdout), true
}

func why(ctx context.Context) error { return context.Cause(ctx) }

func (e env) contextHelper(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if ended := why(ctx); ended != nil {
		return "", ended
	}
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

// absentThenSecond goes to the second source quietly only when the first is not there.
func (e env) absentThenSecond(ctx context.Context) (string, error) {
	res, firstErr := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if firstErr == nil {
		return string(res.Stdout), nil
	}
	if !absent(firstErr) {
		return "", firstErr
	}
	second, err := e.r.Run(ctx, execx.Cmd{Name: "b"})
	if err != nil {
		return "", err
	}
	return string(second.Stdout), nil
}

// failedSaidThenSecond says the first source's failure, then asks the second one.
func (e env) failedSaidThenSecond(ctx context.Context) (string, error) {
	res, firstErr := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if firstErr == nil {
		return string(res.Stdout), nil
	}
	if !absent(firstErr) {
		warnf("a did not work, so b is asked: %v", firstErr)
	}
	second, err := e.r.Run(ctx, execx.Cmd{Name: "b"})
	if err != nil {
		return "", err
	}
	return string(second.Stdout), nil
}

// listed collects the errors of several runs and returns them.
func (e env) listed(ctx context.Context) []error {
	var failed []error
	for _, name := range []string{"a", "b"} {
		_, err := e.r.Run(ctx, execx.Cmd{Name: name})
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", name, err))
			continue
		}
	}
	return failed
}

// listedThenSaid collects the errors and says them joined, when there are any.
func (e env) listedThenSaid(ctx context.Context) {
	var bad []error
	for _, name := range []string{"a", "b"} {
		if _, err := e.r.Run(ctx, execx.Cmd{Name: name}); err != nil {
			bad = append(bad, err)
		}
	}
	if len(bad) > 0 {
		warnf("not every run worked: %v", errors.Join(bad...))
	}
}

// reasonsSaid keeps each failure's text and says them before the last source is asked.
func (e env) reasonsSaid(ctx context.Context) (string, error) {
	var reasons []string
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err == nil {
		return string(res.Stdout), nil
	}
	reasons = append(reasons, "a: "+err.Error())
	warnf("b is asked instead: %v", reasons)
	res, err = e.r.Run(ctx, execx.Cmd{Name: "b"})
	if err != nil {
		return "", err
	}
	return string(res.Stdout), nil
}

type tally struct{ steps []string }

// failed records a step that did not work and says why.
func (t *tally) failed(step string, cause error) {
	t.steps = append(t.steps, step)
	fmt.Fprintf(os.Stderr, "Warning: %s failed (%v)\n", step, cause)
}

// recordedAsFailed gives the error to the tool's record of failed steps, which says it.
func (e env) recordedAsFailed(ctx context.Context, t *tally) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		t.failed("a", err)
	}
	return string(res.Stdout)
}

type stream struct{ w io.Writer }

func (s stream) line(text string) {
	if _, err := io.WriteString(s.w, text+"\n"); err != nil {
		return
	}
}

// note says text through another writer, with more words first.
func (s stream) note(text string) {
	more := "note: " + text
	s.line(more)
}

// saidTwoDeep says the error through a writer that uses a writer.
func (e env) saidTwoDeep(ctx context.Context, s stream) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		s.note(err.Error())
	}
	return string(res.Stdout)
}

func reasonOf(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return "a is not there"
	}
	return "a did not work: " + err.Error()
}

// helperReason returns what a function that carries the error made of it.
func (e env) helperReason(ctx context.Context) (string, string) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		reason := reasonOf(err)
		return "", reason
	}
	return string(res.Stdout), ""
}

type outcome struct {
	out string
	err error
}

func outcomeOf(res execx.Result, err error) outcome { return outcome{string(res.Stdout), err} }

// helperOutcome hands back a record that holds the error.
func (e env) helperOutcome(ctx context.Context) outcome {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	o := outcomeOf(res, err)
	return o
}

// sayUnlessNo says every error but the command's own no.
func sayUnlessNo(err error) {
	if !execx.ExitedNonZero(err) {
		warnf("a could not say: %v", err)
	}
}

func (e env) kindInWriter(ctx context.Context) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		sayUnlessNo(err)
	}
	return string(res.Stdout)
}

// writtenThenReturned gives back the text the error was written into.
func (e env) writtenThenReturned(ctx context.Context) string {
	var b strings.Builder
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		fmt.Fprintf(&b, "a did not work: %v", err)
	}
	b.Write(res.Stdout)
	return b.String()
}

// writtenForCaller writes the error into the text its caller is building.
func (e env) writtenForCaller(ctx context.Context, b *strings.Builder) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		fmt.Fprintf(b, "a did not work: %v", err)
	}
	b.Write(res.Stdout)
}

type page struct{ text strings.Builder }

// ownPage gives back the text of its own record.
func (e env) ownPage(ctx context.Context) string {
	var own page
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		fmt.Fprintf(&own.text, "a did not work: %v", err)
	}
	own.text.Write(res.Stdout)
	return own.text.String()
}

// pageForCaller writes the error into the caller's record.
func (e env) pageForCaller(ctx context.Context, p *page) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err != nil {
		fmt.Fprintf(&p.text, "a did not work: %v", err)
	}
	p.text.Write(res.Stdout)
}

func (e env) stopAsked(err error) bool {
	code := 0
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		code = exit.Code
	}
	return e.r == nil || code == 130
}

// kindBesideAnother asks the error's kind through a helper that asks something else too.
func (e env) kindBesideAnother(ctx context.Context) error {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if e.stopAsked(err) {
		return context.Canceled
	}
	return err
}

type ending struct {
	late bool
	code int
}

// endingOf names each way a bounded run ends: the bound by its context, the rest by the error.
func endingOf(bounded context.Context, err error) (ending, error) {
	switch {
	case err == nil:
		return ending{}, nil
	case errors.Is(bounded.Err(), context.DeadlineExceeded):
		return ending{late: true}, nil
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		return ending{code: exit.Code}, nil
	}
	return ending{}, err
}

func (e env) endingNamed(ctx context.Context) (ending, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	return endingOf(ctx, err)
}

func (e ending) ok() bool { return !e.late && e.code == 0 }

func status(e ending) int {
	switch e.late {
	case true:
		return 124
	}
	return e.code
}

// endingAsked asks the record a helper made of the error, and says every end but success.
func (e env) endingAsked(ctx context.Context) error {
	_, runErr := e.r.Run(ctx, execx.Cmd{Name: "a"})
	end, err := endingOf(ctx, runErr)
	if err != nil {
		return err
	}
	if !end.ok() {
		warnf("a ended with %v", end)
	}
	return nil
}

type codeError struct{ code int }

func (e *codeError) Error() string { return fmt.Sprintf("exit %d", e.code) }

func (e env) endingPassedOn(ctx context.Context) error {
	_, runErr := e.r.Run(ctx, execx.Cmd{Name: "a"})
	end, err := endingOf(ctx, runErr)
	if err != nil {
		return err
	}
	if !end.ok() {
		return &codeError{code: status(end)}
	}
	return nil
}

// textOfText says a text made from a text of the error.
func (e env) textOfText(ctx context.Context) string {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	how := "exit 0"
	if err != nil {
		how = err.Error()
	}
	reason := how + ", no output"
	if len(res.Stderr) > 0 {
		reason = string(res.Stderr) + " (" + how + ")"
	}
	warnf("a did not work: %s", reason)
	return string(res.Stdout)
}

// keptAnswer holds the kind test's answer in a variable before it decides on it.
func keptAnswer(err error) bool {
	gone := errors.Is(err, os.ErrNotExist)
	if gone {
		return true
	}
	return false
}

func (e env) kindKeptFirst(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if err == nil {
		return true, nil
	}
	if keptAnswer(err) {
		return false, nil
	}
	return false, err
}

// ownExit takes an exit error for the answer only when no signal ended the command.
func (e env) ownExit(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 {
		return false, nil
	}
	return err == nil, err
}

// ownCode takes one code for the answer: a killed command's is -1.
func (e env) ownCode(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	var exit *execx.ExitError
	if errors.As(err, &exit) {
		if exit.Code != 1 {
			return false, err
		}
		return false, nil
	}
	return err == nil, err
}

// signalKept settles it by a variable the signal is put in.
func (e env) signalKept(ctx context.Context) (bool, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		killed := exit.Signal
		if killed == 0 {
			return false, nil
		}
	}
	return err == nil, err
}

// codeSwitched names each code it knows.
func (e env) codeSwitched(ctx context.Context) (string, error) {
	_, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	if exit, ok := errors.AsType[*execx.ExitError](err); ok {
		switch exit.Code {
		case 1:
			return "no", nil
		case 2:
			return "unknown", nil
		default:
			return "", err
		}
	}
	return "yes", err
}

// exitedAsked rules the signal out before it takes the exit error.
func (e env) exitedAsked(ctx context.Context) (string, error) {
	res, err := e.r.Run(ctx, execx.Cmd{Name: "a"})
	own := execx.ExitedNonZero(err)
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && own {
		return exit.Stderr, nil
	}
	return string(res.Stdout), err
}

// causeOf is why ctx ended, nil while it has not.
func causeOf(ctx context.Context) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return nil
}

// stopOf asks through causeOf.
func stopOf(ctx context.Context) error {
	if cause := causeOf(ctx); cause != nil {
		return cause
	}
	return nil
}

// oneOf and otherOf call each other, and oneOf asks why the context ended.
func oneOf(ctx context.Context) error {
	if err := otherOf(ctx); err != nil {
		return err
	}
	return context.Cause(ctx)
}

func otherOf(ctx context.Context) error {
	if cause := oneOf(ctx); cause != nil {
		return cause
	}
	return nil
}

// stoppedByOne asks through the one that asks the context itself.
func stoppedByOne(ctx context.Context, f execx.Foregrounder) error {
	exit, err := f.Foreground(execx.Cmd{Name: "a"})
	if stop := oneOf(ctx); stop != nil {
		return stop
	}
	if err != nil {
		return err
	}
	warnf("exit %d", exit.Code)
	return nil
}

// stoppedByOther asks through the one that asks the context only by way of the first.
func stoppedByOther(ctx context.Context, f execx.Foregrounder) error {
	exit, err := f.Foreground(execx.Cmd{Name: "a"})
	if stop := otherOf(ctx); stop != nil {
		return stop
	}
	if err != nil {
		return err
	}
	warnf("exit %d", exit.Code)
	return nil
}

// foregroundStopped ends in the stop, which a helper of a helper asks for, or says the error.
func foregroundStopped(ctx context.Context, f execx.Foregrounder) error {
	exit, err := f.Foreground(execx.Cmd{Name: "a"})
	if stop := stopOf(ctx); stop != nil {
		return stop
	}
	if err != nil {
		return err
	}
	warnf("exit %d", exit.Code)
	return nil
}

func warnf(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
