// Package ccproject is cc-project-dir: the directory host cc starts its session in (Plan
// 00167, issue #90). Claude Code reads a project's .claude/settings.json (its hooks, its status
// line) from the session's working directory only, so a session started anywhere but at the
// top of a git work tree runs without them. cc runs this first and cds to what it prints.
//
// What it does, numbered as its tests are:
//
//   - P1. -h/--help prints the usage on stdout, exit 0. Any other argument is a usage error,
//     exit 64, nothing run.
//   - P2. The checkout the play recorded cannot be read (internal/ccycheckout): exit 1, naming
//     the play that records it, nothing run.
//   - P3. The working directory is inside a git work tree: its top level on stdout, exit 0,
//     nothing asked and nothing on stderr. A subdirectory gives the top, so the session loads
//     the repository's settings.
//   - P4. git not installed: `git is not installed`, exit 1; never reported as "not in a
//     repository". Any other failure to run git, or git refusing for any reason but its own
//     "not a git repository" (a repository owned by another user): exit 1, naming git's words.
//   - P5. Outside a work tree with no one to ask (stdin is not a terminal, or
//     CCY_SESSION_RESTORE is set: a restore has no answer to give): the refusal, exit 1,
//     nothing read.
//   - P6. Outside a work tree at a terminal: the directory is named and the fedora-desktop
//     checkout offered, `[Y/n]` on stderr (ui.Lines). Empty, y or yes (lower, title or upper case) prints the checkout on
//     stdout, exit 0; n or no is the refusal, exit 1. Anything else re-prompts, up to
//     maxTries asks, then the refusal, exit 1. End of input is cancelled: the refusal, exit 1.
//   - P7. The checkout is not a git work tree (moved, deleted): exit 1 before asking, naming
//     it and the play that records it. Git failing on the checkout is reported as git's error.
//
// The refusal names the directory and the ways forward: cd into a project, or run claude.
// stdout is only the directory; every message is on stderr.
package ccproject

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-go-kit/ui"
)

const (
	tool     = "cc-project-dir"
	usage    = "usage: cc-project-dir   (prints the directory cc starts its session in)\n"
	maxTries = 3
	// headingWidth is the width a question's heading wraps to.
	headingWidth = 80
	play         = "playbooks/imports/play-claude-yolo.yml"
)

// App is one run. Every field is a seam a test replaces.
type App struct {
	Runner execx.Runner
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// IsTerminal reports whether a stream is a terminal; it is asked of Stdin.
	IsTerminal func(any) bool
	Getenv     func(string) string
	Getwd      func() (string, error)
	// Checkout reads the fedora-desktop checkout the play recorded (internal/ccycheckout).
	Checkout func() (string, error)
	// RootDir is that checkout, set from Checkout when a run starts.
	RootDir string

	out term.Printer
}

// NewApp is a run of the real process with the checkout read from checkout.
func NewApp(checkout func() (string, error)) *App {
	return &App{
		Runner: execx.OS{}, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		IsTerminal: term.FileIsTerminal, Getenv: os.Getenv, Getwd: os.Getwd, Checkout: checkout,
	}
}

// Run decides the directory and returns the exit code.
func (a *App) Run(ctx context.Context, args []string) term.ExitCode {
	return a.finish(a.run(ctx, args))
}

func (a *App) finish(code term.ExitCode) term.ExitCode {
	if a.out.Err() != nil && code == term.ExitOK {
		return term.ExitFailure
	}
	return code
}

func (a *App) sayf(format string, args ...any) {
	a.out.Print(a.Stderr, fmt.Sprintf(format, args...))
}

func (a *App) failf(format string, args ...any) term.ExitCode {
	a.sayf(tool+": "+format+"\n", args...)
	return term.ExitFailure
}

func (a *App) run(ctx context.Context, args []string) term.ExitCode {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		a.out.Print(a.Stdout, usage)
		return term.ExitOK
	}
	if len(args) > 0 {
		a.sayf("%s: unexpected argument %q\n%s", tool, args[0], usage)
		return term.ExitUsage
	}
	root, err := a.Checkout()
	if err != nil {
		return a.failf("%v", err)
	}
	a.RootDir = root
	cwd, err := a.Getwd()
	if err != nil {
		return a.failf("cannot read the working directory: %v", err)
	}
	git := hostgit.New(a.Runner)
	inside, err := git.ProjectHere(ctx, cwd)
	if err != nil {
		if execx.IsNotInstalled(err) {
			return a.failf("git is not installed, so cc cannot tell whether %s is in a project (re-run %s)", cwd, play)
		}
		return a.failf("%v", err)
	}
	if inside {
		top, err := git.TopLevel(ctx, cwd)
		if err != nil {
			return a.failf("%v", err)
		}
		a.out.Print(a.Stdout, top+"\n")
		return term.ExitOK
	}
	return a.offer(ctx, git, cwd)
}

// offer asks whether to start in the checkout instead of cwd, which is in no work tree.
func (a *App) offer(ctx context.Context, git *gitx.Git, cwd string) term.ExitCode {
	if !a.IsTerminal(a.Stdin) || a.Getenv("CCY_SESSION_RESTORE") != "" {
		return a.refuse(cwd)
	}
	ok, err := git.ProjectHere(ctx, a.RootDir)
	if err != nil {
		return a.failf("cannot tell whether the fedora-desktop checkout the play recorded, %s, is a git work tree: %v", a.RootDir, err)
	}
	if !ok {
		return a.failf("the fedora-desktop checkout the play recorded, %s, is not a git work tree; re-run %s from the checkout", a.RootDir, play)
	}
	a.sayf("cc: %s is not in a git repository, so no project settings (hooks, status line) would load.\n", cwd)
	yes, err := a.ask(ctx)
	if errors.Is(err, ui.ErrCancelled) {
		a.sayf("cc: cancelled.\n")
		return a.refuse(cwd)
	}
	if err != nil {
		a.sayf("cc: %v\n", err)
		return a.refuse(cwd)
	}
	if !yes {
		return a.refuse(cwd)
	}
	a.out.Print(a.Stdout, a.RootDir+"\n")
	return term.ExitOK
}

// ask is the bounded [Y/n] loop (ui.Lines.YesNo), asked on the terminal Stdin.
func (a *App) ask(ctx context.Context) (bool, error) {
	lines := &ui.Lines{In: a.Stdin, Out: a.Stderr, Err: a.Stderr, Prog: tool, Width: headingWidth, IsTerminal: a.IsTerminal, Tries: maxTries}
	return lines.YesNo(ctx, ui.Here("cc", "Project directory"), "Start cc in the fedora-desktop checkout, "+a.RootDir+", instead?", true)
}

func (a *App) refuse(cwd string) term.ExitCode {
	a.sayf("cc: not starting: %s is not in a git repository.\n"+
		"  cd into a project first, or run 'claude' to start a session here without one.\n", cwd)
	return term.ExitFailure
}
