// Command qa-lock runs one command under the QA lock, at low priority: the way a QA entry point
// that is not itself a Go command takes the lock (scripts/qa-go-qa.bash runs go-qa under it).
// Run inside qa-all or qa-changed, which already hold the lock, it inherits their lock and
// waits for nothing. It is a QA tool, not deployed anywhere; scripts/lib/go-tool.bash builds it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qalock"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
	"golang.org/x/mod/modfile"
)

const (
	exitCannotRun   = 2
	exitInterrupted = 130
)

const usageText = `usage: qa-lock [--no-wait] [--toolchain-of GO.MOD] --name NAME --root DIR -- COMMAND [ARG...]

Runs COMMAND under the QA lock of the repository at DIR (QA never runs in parallel), named NAME
in the lock's record, at nice 19 and ionice idle. While another QA run holds the lock this
waits, naming that run on stderr once and then every minute; inside a QA run that holds it,
it waits for nothing. COMMAND's exit code is qa-lock's.

  --no-wait              exit 2 at once, naming the holder, if another QA run holds the lock
  --toolchain-of GO.MOD  run COMMAND with GOTOOLCHAIN set to that go.mod's toolchain line, so
                         go runs on the Go CI runs on, fetched and checked by go itself;
                         a go.mod with no toolchain line is exit 2
  --name NAME            what the lock's record calls this run (e.g. qa-go-qa)
  --root DIR             the checkout whose repository's lock is taken
  -h, --help             this text

QA_LOCK_TIMEOUT   the longest wait as a Go duration (default: as long as the lock is held).
QA_FULL_PRIORITY  1 runs at the priority started with.

Exit codes: COMMAND's own; 2 bad usage, the lock not taken, or COMMAND not run to an exit;
130 interrupted.
`

func main() {
	if err := proc.OSPriority().Ensure(); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: qa-lock: %v\n", err)
		os.Exit(exitCannotRun)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], osDeps())
	stop()
	os.Exit(code)
}

// deps is what a run touches: the lock, the process seam and the streams.
type deps struct {
	taker  func(name string) qalock.Taker
	runner proc.Runner
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
}

func osDeps() deps {
	return deps{
		taker:  func(name string) qalock.Taker { return qalock.OSTaker(name, os.Stderr) },
		runner: proc.OS{},
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
	}
}

// options is the parsed command line.
type options struct {
	help, noWait            bool
	name, root, toolchainOf string
	command                 []string
}

func run(ctx context.Context, args []string, d deps) int {
	if cmdmain.RefuseClosedStdout() {
		return exitCannotRun
	}
	out, errOut := emit.New(d.stdout), emit.New(d.stderr)
	return emit.Finish(out, errOut, held(ctx, args, d, out, errOut), exitCannotRun)
}

// held is a run after the stdout check: parse, take the lock, run the command, let go.
func held(ctx context.Context, args []string, d deps, out, errOut *emit.Emitter) int {
	opts, err := parseArgs(args)
	if err != nil {
		errOut.Line("ERROR: qa-lock: " + err.Error())
		errOut.Block(usageText)
		return exitCannotRun
	}
	if opts.help {
		out.Block(usageText)
		return 0
	}
	var env []string
	if opts.toolchainOf != "" {
		toolchain, err := toolchainLine(opts.toolchainOf)
		if err != nil {
			errOut.Line(fmt.Sprintf("ERROR: %s: %v", opts.name, err))
			return exitCannotRun
		}
		env = []string{"GOTOOLCHAIN=" + toolchain}
	}
	release, err := d.taker(opts.name)(ctx, opts.root, opts.noWait)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return exitInterrupted
		}
		errOut.Line(fmt.Sprintf("ERROR: %s: %v", opts.name, err))
		return exitCannotRun
	}
	ended := runCommand(ctx, d, opts, env, errOut)
	if err := release(); err != nil {
		errOut.Line(fmt.Sprintf("ERROR: %s: cannot release the QA lock: %v", opts.name, err))
		return exitCannotRun
	}
	return exitCode(ended)
}

// toolchainLine is the toolchain a go.mod names ("go1.26.11"); a go.mod with none is an error.
func toolchainLine(goMod string) (string, error) {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return "", fmt.Errorf("cannot read %s for its toolchain line: %w", goMod, err)
	}
	mod, err := modfile.Parse(goMod, data, nil) // ParseLax drops the toolchain line
	if err != nil {
		return "", fmt.Errorf("cannot parse %s: %w", goMod, err)
	}
	if mod.Toolchain == nil {
		return "", fmt.Errorf("%s has no toolchain line, so there is no Go to run the gate on", goMod)
	}
	return mod.Toolchain.Name, nil
}

// runEnd is how the command's run ended: the runner's verdict first, the command's own exit
// status only for a command run to an exit of its own.
type runEnd int

const (
	runExited runEnd = iota
	runNotToAnExit
	runInterrupted
)

// outcome is a run's end, and the command's exit status when it exited on its own.
type outcome struct {
	end    runEnd
	status int
}

// exitCode is the exit code qa-lock reports for an outcome: the command's own status, or the
// documented code for a run the runner ended.
func exitCode(o outcome) int {
	switch o.end {
	case runNotToAnExit:
		return exitCannotRun
	case runInterrupted:
		return exitInterrupted
	case runExited:
	}
	return o.status
}

// runCommand runs the command with this process's streams and env added, and returns how it
// ended.
func runCommand(ctx context.Context, d deps, opts options, env []string, errOut *emit.Emitter) outcome {
	res, err := d.runner.Run(ctx, proc.Cmd{Argv: opts.command, Env: env, Stdin: d.stdin, StdoutTo: d.stdout, StderrTo: d.stderr})
	switch {
	case err != nil:
		errOut.Line(fmt.Sprintf("ERROR: %s: cannot run %s: %v", opts.name, opts.command[0], err))
		return outcome{end: runNotToAnExit}
	case ctx.Err() != nil:
		return outcome{end: runInterrupted}
	case res.TimedOut:
		errOut.Line(fmt.Sprintf("ERROR: %s: %s did not finish within its bound", opts.name, opts.command[0]))
		return outcome{end: runNotToAnExit}
	case res.Leftover:
		errOut.Line(fmt.Sprintf("ERROR: %s: %s left a process holding its output, which was killed", opts.name, opts.command[0]))
		return outcome{end: runNotToAnExit}
	case res.Code < 0:
		errOut.Line(fmt.Sprintf("ERROR: %s: %s was killed by a signal", opts.name, opts.command[0]))
		return outcome{end: runNotToAnExit}
	}
	return outcome{end: runExited, status: res.Code}
}

// parseArgs reads the command line: the flags, then "--" and the command.
func parseArgs(args []string) (options, error) {
	var opts options
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; arg {
		case "-h", "--help":
			opts.help = true
			return opts, nil
		case "--no-wait":
			opts.noWait = true
		case "--name", "--root", "--toolchain-of":
			if i+1 >= len(args) || args[i+1] == "" || args[i+1][0] == '-' {
				return options{}, fmt.Errorf("%s needs a value", arg)
			}
			i++
			switch arg {
			case "--name":
				opts.name = args[i]
			case "--root":
				opts.root = args[i]
			default:
				opts.toolchainOf = args[i]
			}
		case "--":
			opts.command = args[i+1:]
			return opts, opts.complete()
		default:
			return options{}, fmt.Errorf("unknown argument '%s'", arg)
		}
	}
	return options{}, errors.New("no command: give it after --")
}

// complete is whether a parsed command line names everything a run needs.
func (o options) complete() error {
	switch {
	case o.name == "":
		return errors.New("--name is required")
	case o.root == "":
		return errors.New("--root is required")
	case len(o.command) == 0:
		return errors.New("no command after --")
	}
	return nil
}
