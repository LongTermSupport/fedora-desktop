// Package plancoherence is the Plan 00069 gate: a PLAN.md task list must say one thing. It reads
// every CLAUDE/Plan/**/PLAN.md, active and archived, and reports two incoherences that Plan 00068
// found by hand (its D26 to D28):
//
// C1 A done task (box ticked, or the done icon) with an open child (box unticked, or the open
// icon). A child is a checkbox indented under it, or a task whose number extends the parent's
// (Task 3.1.2 under Task 3.1). A box that disagrees with its own icon is neither done nor open.
// C2 An open task whose body (its line and the lines indented under it) says DEFERRED, in any case: parked work
// is not outstanding work, and an open box tells the next reader to do it.
//
// Cancelled plans are not read (their open boxes were never going to be done), nor are fenced code blocks. There is deliberately no size or line-count check: size was the
// symptom of appending corrections, not the defect. Each finding names file:line and the fix. Exit
// 0 clean, 1 a finding, 2 the run could not complete (no plan found, an unreadable file). The hooks
// daemon's own plan QA has no such check and its tree is not edited here, so this is a local gate.
package plancoherence

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootargs"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// ExitCode is the status qa-plan-coherence exits with.
type ExitCode int

// The statuses callers read: 0 clean, 1 a finding, 2 the run could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// Env is everything the command touches outside the repository tree.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	// Cwd is the default root when neither --root nor --scripts is given.
	Cwd string
	// Resolve makes a root free of symlinks (filepath.EvalSymlinks).
	Resolve rootpath.Eval
	// Open returns the file system rooted at a directory.
	Open func(root string) fs.FS
}

const usageText = `usage: qa-plan-coherence [--root DIR] [--scripts DIR]

Plan 00069: every CLAUDE/Plan/**/PLAN.md task list must say one thing: no ticked task with an open
child, and no open task whose body says DEFERRED. Edit PLAN.md in place to fix a finding.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	opts, err := rootargs.Strict(args)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		if unknown, isUnknown := errors.AsType[*rootargs.UnknownArgError](err); isUnknown && unknown != nil {
			errOut.Block(usageText)
		}
		return ExitCannotRun
	}
	if opts.Help {
		out.Block(usageText)
		return ExitOK
	}
	root, err := rootpath.RootVia(env.Resolve, env.Cwd, opts.Root, opts.Scripts)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	return judge(scan(env.Open(root)), out, errOut)
}

// judge reports a scan: every problem and finding on stderr, the counted OK line on stdout.
func judge(r result, out, errOut *emit.Emitter) ExitCode {
	if len(r.problems) == 0 && r.examined == 0 {
		r.problems = append(r.problems, "examined 0 PLAN.md files; the search matched nothing, so this gate certified nothing")
	}
	for _, p := range r.problems {
		errOut.Line("ERROR: " + p)
	}
	if n := len(r.findings); n > 0 {
		errOut.Line(fmt.Sprintf("ERROR: %d plan coherence finding(s) across %d PLAN.md file(s) examined:", n, r.examined))
		for _, f := range r.findings {
			errOut.Line("  " + f)
		}
	}
	switch {
	case len(r.problems) > 0:
		return ExitCannotRun
	case len(r.findings) > 0:
		return ExitFailed
	}
	out.Line(fmt.Sprintf("PLAN-COHERENCE-OK: %d PLAN.md file(s) examined, no incoherent task list", r.examined))
	return ExitOK
}
