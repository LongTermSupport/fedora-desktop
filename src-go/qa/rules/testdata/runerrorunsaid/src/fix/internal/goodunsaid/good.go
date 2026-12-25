// Package goodunsaid has runs whose error is returned, tested for its kind, or said.
package goodunsaid

import (
	"context"
	"errors"
	"fmt"
	"os"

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

func warnf(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }
