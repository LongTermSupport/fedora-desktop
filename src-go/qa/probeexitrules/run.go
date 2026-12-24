package probeexitrules

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/emit"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
)

// ExitCode is the status qa-probe-exit-rules exits with.
type ExitCode int

// The statuses callers read: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage
// or the run could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// The rule identifiers, as every finding prints them. The shell one names the section of
// CLAUDE/QA.md that documents both halves.
const (
	ShellRuleID  = "probe-exit-read-as-answer-shell"
	PythonRuleID = "probe-exit-read-as-answer-python"
)

// Where the rule and its fixtures live, relative to the repository root.
const (
	rulesPath     = ".semgrep/probe-exit.yml"
	pyFixturePath = ".semgrep/probe-exit.py"
	shFixtureTree = "tests/fixtures/probe-exit-shell/"
	flaggedPath   = shFixtureTree + "flagged.bash"
	cleanPath     = shFixtureTree + "clean.bash"
	semgrepTree   = ".semgrep/"
)

// ownedElsewhere are trees inside the class that another repository owns. They are left out of
// the judged files, named or not, because a fix there is made in that repository: the ccy tree
// is lts-agentic-ccy's (its instances are referred as LongTermSupport/lts-agentic-ccy#250).
// files/opt/claude-yolo/ reaches no host: the image copies the ccy release's tree, where the
// instance is referred to the same issue. Plan 00270 Task 4.4 unit O deletes that copy and this
// entry together. Its agent-bus part (ownedHere) is this repository's and stays judged.
var (
	ownedElsewhere = []string{"files/var/local/claude-yolo/", "files/opt/claude-yolo/"}
	ownedHere      = []string{"files/opt/claude-yolo/optional/agent-bus/"}
)

// The options that take a value.
const (
	flagRoot    = "--root"
	flagScripts = "--scripts"
)

// Timeouts bound each process.
const (
	versionTimeout = 2 * time.Minute
	semgrepTimeout = 15 * time.Minute
)

// Env is everything the command touches outside the repository tree.
type Env struct {
	Stdout, Stderr io.Writer
	// Cwd is the default root when neither --root nor --scripts is given.
	Cwd string
	// Runner starts git (through discovery) and semgrep.
	Runner proc.Runner
}

const usageText = `usage: qa-probe-exit-rules [--root DIR] [--scripts DIR] [PATH...]

The rule probe-exit-read-as-answer: a probe whose answer is read from its exit status alone,
where a non-zero status the probe or the command carrying it also gives for its own failure is
read as the negative answer. Shell files, shell templates (.j2) and the scripts plays run and
write are judged by the shell rule in this tool; Python by semgrep (.semgrep/probe-exit.yml).
Each half is first proven against its fixture. The ccy trees (files/var/local/claude-yolo/, and
files/opt/claude-yolo/ but its optional/agent-bus/) are not judged: the ccy repository owns them.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every tracked one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file that does not parse, a file handed to semgrep
not scanned).
`

// options is the parsed command line.
type options struct {
	help    bool
	root    string
	scripts string
	paths   []string
}

// parseArgs reads the command line; an unknown option is a usage error.
func parseArgs(args []string) (options, error) {
	var opts options
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "-h" || arg == "--help":
			opts.help = true
		case arg == flagRoot || arg == flagScripts:
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return opts, fmt.Errorf("%s needs a value", arg)
			}
			i++
			if arg == flagRoot {
				opts.root = args[i]
			} else {
				opts.scripts = args[i]
			}
		case strings.HasPrefix(arg, "-"):
			return opts, fmt.Errorf("unknown argument '%s'", arg)
		default:
			opts.paths = append(opts.paths, arg)
		}
	}
	return opts, nil
}

// failure is a run that ended early with exit 1: a rule that failed its proof.
type failure struct{ msg string }

func (f *failure) Error() string { return f.msg }

func failed(format string, args ...any) error {
	return &failure{msg: fmt.Sprintf(format, args...)}
}

// gate is one run.
type gate struct {
	env     Env
	root    string
	scripts string
	out     *emit.Emitter
}

// Main runs the gate and returns the exit status.
func Main(args []string, env Env) ExitCode {
	out, errOut := emit.New(env.Stdout), emit.New(env.Stderr)
	code := mainCode(args, env, out, errOut)
	return emit.Finish(out, errOut, code, ExitCannotRun)
}

func mainCode(args []string, env Env, out, errOut *emit.Emitter) ExitCode {
	opts, err := parseArgs(args)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		errOut.Block(usageText)
		return ExitCannotRun
	}
	if opts.help {
		out.Block(usageText)
		return ExitOK
	}
	root, err := rootpath.Root(env.Cwd, opts.root, opts.scripts)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		return ExitCannotRun
	}
	g := &gate{env: env, root: root, scripts: filepath.Join(root, "scripts"), out: out}
	if opts.scripts != "" {
		g.scripts = opts.scripts
	}
	code, err := g.run(opts.paths)
	if err != nil {
		errOut.Line("ERROR: " + err.Error())
		if f, ok := errors.AsType[*failure](err); ok && f != nil {
			return ExitFailed
		}
		return ExitCannotRun
	}
	return code
}

// run is the whole check: the tool, the proofs, the files, the judgement.
func (g *gate) run(paths []string) (ExitCode, error) {
	ctx := context.Background()
	if err := g.requireSemgrep(ctx); err != nil {
		return ExitCannotRun, err
	}
	if err := g.proveRules(ctx); err != nil {
		return ExitCannotRun, err
	}
	sets, err := g.files(paths)
	if err != nil {
		return ExitCannotRun, err
	}
	found, err := g.scan(ctx, sets)
	if err != nil {
		return ExitCannotRun, err
	}
	return g.finish(sets, found), nil
}

// semgrepVersion runs `semgrep --version` under its bound.
func (g *gate) semgrepVersion(ctx context.Context) (proc.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	return g.runTool(ctx, versionTimeout, "semgrep", "--version")
}

// runSemgrep runs one semgrep scan or self-test under its bound.
func (g *gate) runSemgrep(ctx context.Context, argv []string) (proc.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, semgrepTimeout)
	defer cancel()
	return g.runTool(ctx, semgrepTimeout, argv...)
}

// runTool runs one process under ctx, whose bound is limit. A command that could not start or
// timed out is an error; one that ran and exited non-zero is a Result.
func (g *gate) runTool(ctx context.Context, limit time.Duration, argv ...string) (proc.Result, error) {
	res, err := g.env.Runner.Run(ctx, proc.Cmd{Argv: argv, Dir: g.root})
	switch {
	case err != nil:
		return res, fmt.Errorf("%s: %w", argv[0], err)
	case res.TimedOut:
		return res, fmt.Errorf("%s did not finish within %s", argv[0], limit)
	case res.Leftover:
		return res, fmt.Errorf("%s left a process holding its output open", argv[0])
	}
	return res, nil
}

// scrub is semgrep's own text with the checkout path taken out: it names files by their absolute
// path, and no checkout path may reach the output.
func (g *gate) scrub(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, g.root+"/", ""), g.root, ".")
}

// path is a file of the repository under the root.
func (g *gate) path(rel string) string {
	return filepath.Join(g.root, filepath.FromSlash(rel))
}

// readFile reads a file of the repository.
func (g *gate) readFile(rel string) ([]byte, error) {
	data, err := os.ReadFile(g.path(rel))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", rel, err)
	}
	return data, nil
}
