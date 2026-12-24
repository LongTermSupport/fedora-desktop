// Command edgelock is qa-lock at the red commit (427f02550): held is the command's exit edge and
// holds the child's status, so its own exits stand beside the child's, and runCommand is a status
// source, whose constants were the runner's verdicts written where the child's status went.
package main

import (
	"context"
	"errors"
	"os"

	"fix/qa/internal/proc"
)

const (
	exitCannotRun   = 2
	exitInterrupted = 130
)

func main() {
	var r proc.Runner
	code := run(context.Background(), os.Args[1:], r)
	os.Exit(code)
}

// finish is emit.Finish: the code, or cannot-run when a stream could not be written.
func finish[C comparable](code, cannotRun C, failed bool) C {
	if failed {
		return cannotRun
	}
	return code
}

func run(ctx context.Context, args []string, r proc.Runner) int {
	if len(args) == 0 {
		return exitCannotRun
	}
	return finish(held(ctx, args, r), exitCannotRun, false)
}

// held is qa-lock's held: a usage error, a missing toolchain line, an interrupted lock wait, a
// lock error and a release error are its own exits, 2 and 130. Its result reaches os.Exit
// straight (finish's code, run's return, main's local), but it returns the child's status too, so
// a child's own 2 or 130 reads the same.
func held(ctx context.Context, args []string, r proc.Runner) int {
	if args[0] == "-" {
		return exitCannotRun // want `2, a value the runner decided`
	}
	if args[0] == "-h" {
		return 0
	}
	if args[0] == "--toolchain-of" {
		return refused()
	}
	release, err := take(ctx)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return exitInterrupted // want `130, a value the runner decided`
		}
		return exitCannotRun // want `2, a value the runner decided`
	}
	code := runCommand(ctx, r, args)
	if err := release(); err != nil {
		return exitCannotRun // want `2, a value the runner decided`
	}
	return code
}

// refused is a refusal decided before any child is run. NARROWING: it holds no outcome of a run,
// and its result reaches os.Exit straight, so its constant is the command's documented contract.
func refused() int { return exitCannotRun }

// take is the lock.
func take(ctx context.Context) (func() error, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return func() error { return nil }, nil
}

// runCommand writes the runner's verdicts where the command's status goes (finding 17). It is
// not the exit edge: held holds its result in a local before returning it. Its 127 is a start
// failure decided before the run, the case the edge narrowing must not spare.
func runCommand(ctx context.Context, r proc.Runner, argv []string) int {
	if len(argv) < 2 {
		return 127 // want `127, a value the runner decided`
	}
	res, err := r.Run(ctx, proc.Cmd{Argv: argv})
	switch {
	case err != nil:
		return exitCannotRun // want `2, a value the runner decided`
	case ctx.Err() != nil:
		return exitInterrupted // want `130, a value the runner decided`
	case res.Code < 0:
		return exitCannotRun // want `2, a value the runner decided`
	}
	return res.Code
}
