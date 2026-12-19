package sysupdate

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

//go:embed usage.txt
var usageText string

// InstalledPath is where the play puts the command; run as a user it hands itself to sudo by
// this path, never by argv[0], so a copy elsewhere is never what runs as root.
const InstalledPath = "/usr/local/bin/update-only"

const tool = "update-only"

// App is one update-only invocation: the update steps, then one REBOOT-NEEDED line, and no
// shutdown or reboot, whatever the verdict.
type App struct {
	Env    Env
	IsRoot bool
}

// Run is the whole command; it returns the exit code.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	env := a.Env
	var p term.Printer
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			p.Print(env.Stdout, usageText)
			return term.ExitOK
		}
	}
	if len(args) == 1 && args[0] == "--boot-floor" {
		// Reads /boot only, as any user: the dnf actions hook runs it as root, a person as
		// themselves, and it is never handed to sudo.
		return a.bootFloor()
	}
	if len(args) == 1 && args[0] == "--newest-kernel" {
		// Reads /boot only, as any user, like --boot-floor.
		return a.newestKernel()
	}
	tidy := len(args) == 1 && args[0] == "--tidy"
	if len(args) > 0 && !tidy {
		p.Print(env.Stderr, fmt.Sprintf("%s: takes no arguments but --tidy, --boot-floor or --newest-kernel, got %q. See '%s --help'.\n", tool, strings.Join(args, " "), tool))
		return term.ExitUsage
	}
	if tidy && !a.IsRoot {
		// The sudoers rule admits update-only with no arguments only, so --tidy is never
		// handed to sudo: shutdown-with-update, already root, is what runs it.
		p.Print(env.Stderr, fmt.Sprintf("Error: %s --tidy runs as root only; shutdown-with-update runs it after its updates.\n", tool))
		return term.ExitUsage
	}
	if !a.IsRoot {
		return a.handToSudo(ctx)
	}
	user := env.Getenv("SUDO_USER")
	if user == "" || user == "root" {
		p.Print(env.Stderr, fmt.Sprintf("Error: run %s as the desktop user whose Flatpaks and tools are to be updated (it hands itself to sudo), not from a root shell.\n", tool))
		return term.ExitFailure
	}
	if tidy {
		return a.tidy(ctx)
	}
	// The steps' own output is progress, not the answer: it goes to stderr with the rest, so
	// stdout holds the verdict line alone.
	quiet := *env.Sudo
	quiet.Stdout = env.Stderr
	env.Sudo = &quiet
	res := Run(ctx, env, Options{User: user})
	needed, reason, err := Verdict(ctx, env)
	code := term.ExitOK
	switch {
	case err != nil:
		p.Print(env.Stderr, fmt.Sprintf("Error: %v\n", err))
		Journal(ctx, env, fmt.Sprintf("update-only could not tell whether a reboot is needed: %v", err))
		p.Print(env.Stdout, "REBOOT-NEEDED: unknown (see the error above)\n")
		code = term.ExitFailure
	case needed:
		p.Print(env.Stdout, fmt.Sprintf("REBOOT-NEEDED: yes (%s)\n", reason))
	default:
		p.Print(env.Stdout, "REBOOT-NEEDED: no\n")
	}
	if len(res.Failed) > 0 {
		summary := "update steps that failed: " + strings.Join(res.Failed, ", ")
		p.Print(env.Stderr, fmt.Sprintf("Warning: %s (journalctl -t %s)\n", summary, JournalTag))
		Journal(ctx, env, summary)
		code = term.ExitFailure
	}
	return code
}

// tidy is update-only --tidy: the clean-up alone, with no update and no verdict line; a part
// that failed makes the exit non-zero, after every part has run.
func (a App) tidy(ctx context.Context) term.ExitCode {
	failed := Tidy(ctx, a.Env)
	if len(failed) == 0 {
		return term.ExitOK
	}
	var p term.Printer
	summary := "clean-up parts that failed: " + strings.Join(failed, ", ")
	p.Print(a.Env.Stderr, fmt.Sprintf("Warning: %s (journalctl -t %s)\n", summary, JournalTag))
	Journal(ctx, a.Env, summary)
	return term.ExitFailure
}

// handToSudo runs this same command as root through the sudoers rule that admits it.
func (a App) handToSudo(ctx context.Context) term.ExitCode {
	err := a.Env.Sudo.Run(ctx, InstalledPath)
	if err == nil {
		return term.ExitOK
	}
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Signal == 0 {
		return term.FromChild(exit.Code)
	}
	var p term.Printer
	p.Print(a.Env.Stderr, fmt.Sprintf("Error: could not run %s through sudo: %v\n", tool, err))
	return term.ExitFailure
}
