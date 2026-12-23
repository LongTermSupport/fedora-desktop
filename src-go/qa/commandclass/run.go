package commandclass

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/emit"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootargs"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/rootpath"
)

// ExitCode is the status qa-command-class exits with.
type ExitCode int

// The statuses callers read.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// Env is everything the command touches outside its own logic.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	// Cwd is the root when neither --root nor --scripts is given.
	Cwd      string
	Resolve  rootpath.Eval
	ReadFile func(string) ([]byte, error)
	// DirFS opens the repository as a file system.
	DirFS func(string) fs.FS
}

const usageText = `usage: qa-command-class [--root DIR | --scripts DIR]

The machine-only command name gate (Plan 00286): every command the plays or the ccy image
install into a PATH directory declares HUMAN, MACHINE or BOTH in src-go/command-classes.tsv,
and a MACHINE command on PATH is named _<family>-<name> unless its row records why not. The
commands of the image's global npm packages are declared in src-go/command-classes-npm.tsv. One
command name declared in two PATH directories of one machine is a finding: the earlier one
shadows the other.

  --root DIR      the repository root (default: the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text

Exit codes: 0 every install declared and named right, 1 a finding, 2 the run could not judge.
`

// Main runs the command and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	return emit.Finish(out, errOut, run(args, env, out, errOut), ExitCannotRun)
}

func run(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	opts, err := rootargs.Strict(args)
	if err != nil {
		errOut.Line("ERROR: qa-command-class: " + err.Error())
		var unknown *rootargs.UnknownArgError
		if errors.As(err, &unknown) {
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
		errOut.Line("ERROR: qa-command-class: " + err.Error())
		return ExitCannotRun
	}
	body, err := env.ReadFile(filepath.Join(root, TablePath))
	if err != nil {
		errOut.Line(fmt.Sprintf("ERROR: qa-command-class: cannot read %s: %v", TablePath, err))
		return ExitCannotRun
	}
	rows, err := Parse(string(body))
	if err != nil {
		errOut.Line("ERROR: qa-command-class: " + err.Error())
		return ExitCannotRun
	}
	res, installs, err := Gate(env.DirFS(root), rows)
	if err != nil {
		errOut.Line("ERROR: qa-command-class: cannot read the installs: " + err.Error())
		return ExitCannotRun
	}
	placed := len(installs) - res.Unplaced
	coverage := fmt.Sprintf("COVERAGE: %d of %d rows matched to an install found (%d linked at run time, each checked against its linker); "+
		"%d dest(s) in a templated directory not judged; shell and command tasks are not read; "+
		"npm -g packages are read with the commands %s declares; pip and pipx installs are not read",
		res.Matched, res.Discoverable, len(rows)-res.Discoverable, res.Unplaced, NpmTablePath)
	if len(res.Findings) > 0 {
		for _, f := range res.Findings {
			errOut.Line("✗ " + f)
		}
		errOut.Line(coverage)
		errOut.Line(fmt.Sprintf("✗ qa-command-class: %d finding(s) over %d install(s) and %d row(s)", len(res.Findings), placed, len(rows)))
		return ExitFailed
	}
	out.Line(coverage)
	out.Line(fmt.Sprintf("COMMAND-CLASS-OK: %d install(s) onto PATH, each declared in %s and named for its class", placed, TablePath))
	return ExitOK
}
