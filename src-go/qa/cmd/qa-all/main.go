// Command qa-all is the full QA run, which GitHub CI runs on every push: every gate of
// scripts/qa-gates.tsv in order, one stage line each, a machine report and one verdict. It is a
// QA tool, not deployed anywhere; scripts/qa-all.bash builds and runs it.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/all"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qalock"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qaverdict"
)

func main() {
	// The whole run is a background job (nice 19, ionice idle): this re-executes itself low.
	if err := proc.OSPriority().Ensure(); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: qa-all: %v\n", err)
		os.Exit(int(all.ExitCannotRun))
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(all.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: qa-all: working directory: %v\n", err)
		return int(all.ExitCannotRun)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return int(all.Main(ctx, args, newEnv(cwd)))
}

// newEnv is the run's real environment; Tick is what turns each gate's time on.
func newEnv(cwd string) all.Env {
	return all.Env{
		Getenv:   os.Getenv,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		Runner:   proc.OS{},
		NewToken: newToken,
		Cwd:      cwd,
		Lock:     qalock.OSTaker("qa-all", os.Stderr),
		Umask:    syscall.Umask,
		Locate: func(ctx context.Context, root string) (qaverdict.Target, error) {
			return qaverdict.Locate(ctx, proc.OS{}, root)
		},
		Now:  time.Now,
		Tick: time.Now,
	}
}

// newToken names one run's counts file: the process and the instant, so a file left by another
// run or written by something that never read this run's arguments does not match.
func newToken() string {
	return fmt.Sprintf("qa-all-%d-%d", os.Getpid(), time.Now().UnixNano())
}
