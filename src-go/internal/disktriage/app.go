package disktriage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// base is the ref a worktree's branch must be merged into: the remote's default branch.
const base = "origin/HEAD"

const usage = `Usage: disk-triage [--repo DIR]
       disk-triage reclaim [--apply] [--repo DIR]

Without a verb, reads only: lists what holds disk, grouped by habit, each with the one command
that reclaims it, or the reason it is kept. "reclaim" runs those commands: a dry run that says
what it would run, unless --apply. A command is offered only for what is proven safe to remove.

  --repo DIR   the git repository whose worktrees are judged, by its top directory, not one
               below it (default: the current directory)
  --apply      run the reclaim commands (reclaim only)
`

// App is the command, over the machine it reads and acts on.
type App struct {
	Git    Git
	Disk   Disk
	Stdout io.Writer
	Stderr io.Writer
	Getwd  func() (string, error)
}

// OSApp is the command on the real machine.
func OSApp() App {
	return App{
		Git:    gitx.New(execx.OS{}),
		Disk:   func(dir string) (fs.FS, error) { return os.DirFS(dir), nil },
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Getwd:  os.Getwd,
	}
}

// HelpVerbs is the command's verbs, each of which answers --help (internal/helpcheck).
func HelpVerbs() [][]string { return [][]string{{"reclaim"}} }

type options struct {
	reclaim, apply, help bool
	repo                 string
}

func parse(args []string) (options, error) {
	var o options
	if len(args) > 0 && args[0] == "reclaim" {
		o.reclaim = true
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			o.help = true
		case "--apply":
			if !o.reclaim {
				return o, errors.New("--apply belongs to the reclaim verb")
			}
			o.apply = true
		case "--repo":
			i++
			if i >= len(args) || args[i] == "" {
				return o, errors.New("--repo needs a directory")
			}
			o.repo = args[i]
		default:
			return o, fmt.Errorf("unknown argument %q", args[i])
		}
	}
	return o, nil
}

// firstError is a writer that remembers the first error its stream gave.
type firstError struct {
	w   io.Writer
	err error
}

func (f *firstError) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if err != nil && f.err == nil {
		f.err = err
	}
	return n, err
}

// Run reports, or reclaims, and returns the exit code. A report that could not be written is
// a failure, named on stderr: an exit 0 would tell a caller its answer arrived. A closed pipe
// never gets here: Go ends a process that writes to one on stdout or stderr by SIGPIPE, as any
// filter is ended. What does get here is a closed descriptor, a full disk, a failing redirect.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	out, errOut := &firstError{w: a.Stdout}, &firstError{w: a.Stderr}
	a.Stdout, a.Stderr = out, errOut
	code := a.run(ctx, args, out)
	if out.err == nil || code != term.ExitOK {
		return code
	}
	a.say(a.Stderr, "disk-triage: cannot write the report: %v\n", out.err)
	return term.ExitFailure
}

// lostReport names a stdout that failed and how many removals ran before the run stopped.
func (a App) lostReport(out *firstError, removed int) term.ExitCode {
	noun := "removals"
	if removed == 1 {
		noun = "removal"
	}
	a.say(a.Stderr, "disk-triage: cannot write the report: %v; stopped after %d %s\n", out.err, removed, noun)
	return term.ExitFailure
}

func (a App) run(ctx context.Context, args []string, out *firstError) term.ExitCode {
	o, err := parse(args)
	if err != nil {
		a.say(a.Stderr, "disk-triage: %v\n%s", err, usage)
		return term.ExitUsage
	}
	if o.help {
		a.say(a.Stdout, "%s", usage)
		return term.ExitOK
	}
	if o.repo == "" {
		if o.repo, err = a.Getwd(); err != nil {
			a.say(a.Stderr, "disk-triage: no --repo and no current directory: %v\n", err)
			return term.ExitFailure
		}
	}
	trees, err := Worktrees(ctx, a.Git, a.Disk, o.repo, base)
	if err != nil {
		a.say(a.Stderr, "disk-triage: %v\n", err)
		return term.ExitFailure
	}
	if o.reclaim {
		return a.reclaim(ctx, o, trees, out)
	}
	a.say(a.Stdout, "worktrees (%d beside the main checkout)\n", len(trees))
	for _, w := range trees {
		if w.Refusal != "" {
			a.say(a.Stdout, "  kept: %s (%s)\n", printable(w.Path), printable(w.Refusal))
			continue
		}
		a.say(a.Stdout, "  reclaim: %s\n", w.Reclaim)
	}
	return term.ExitOK
}

// reclaim removes, or with no --apply only names, each proven-safe worktree. The removal is
// the kit's, which never forces: git's own refusal stops it and is reported.
func (a App) reclaim(ctx context.Context, o options, trees []Worktree, out *firstError) term.ExitCode {
	if !o.apply {
		a.say(a.Stdout, "dry run: nothing is removed; add --apply to run these\n")
	} else {
		a.say(a.Stdout, "removing the worktrees proven safe\n")
	}
	failed, removed := 0, 0
	for _, w := range trees {
		if w.Refusal != "" {
			continue
		}
		if !o.apply {
			a.say(a.Stdout, "  would run: %s\n", w.Reclaim)
			continue
		}
		if out.err != nil {
			// Never delete what cannot be reported: stop at the first lost line.
			return a.lostReport(out, removed)
		}
		if err := a.Git.RemoveWorktree(ctx, o.repo, w.Path); err != nil {
			a.say(a.Stderr, "disk-triage: %s: %v\n", printable(w.Path), err)
			failed++
			continue
		}
		removed++
		a.say(a.Stdout, "  removed: %s\n", printable(w.Path))
	}
	if out.err != nil && o.apply {
		return a.lostReport(out, removed)
	}
	if failed > 0 {
		return term.ExitFailure
	}
	return term.ExitOK
}

// say writes to a stream. Run's wrappers hold each stream's first write error, so a failure
// is not lost here; a stderr that cannot be written has nowhere left to report to.
func (a App) say(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return // Run's firstError wrapper holds this error; a dead stderr has nowhere to report
	}
}
