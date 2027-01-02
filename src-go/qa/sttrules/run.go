// Package sttrules is the gate for the rules in .semgrep/speech-to-text.yml: a model judged
// present from its cache snapshot, a dropdown label that explains itself, a test whose pass
// hangs on a wall-clock margin too tight for a loaded host, and a job's end published before its
// cleanup. The same engine runs .semgrep/hook-handlers.yml as a gate of its own (HookHandlers:
// code the hooks daemon loads resolving a path against the daemon's working directory),
// .semgrep/walk-open.yml (WalkOpen: a walked directory entry opened unchecked) and
// .semgrep/stdin-wait.yml (StdinWait: stdin read directly, which can wait silently for ever) and
// .semgrep/exit-count.yml (ExitCount: rpm's exit status, a count, read as a fixed code) and
// .semgrep/statvfs-size.yml (StatvfsSize: a statvfs block count sized by the I/O size) and
// .semgrep/path-run-import.yml (PathRunImport: a runnable file whose own-package import works
// only under python3 -m). The
// rules are semgrep data, proven against a fixture per language on every run; this package
// owns what is scanned, the proof that every rule still matches, and the refusal to pass over a
// file the analyser did not read. The specification is the plan's SPEC-qa-speech-to-text-rules.md.
package sttrules

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
)

// ExitCode is the status qa-speech-to-text-rules exits with.
type ExitCode int

// The statuses callers read: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage
// or the run could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// The speech-to-text rule file and its two fixtures, relative to the repository root.
const (
	ruleFile      = ".semgrep/speech-to-text.yml"
	jsFixtureFile = ".semgrep/speech-to-text.js"
	pyFixtureFile = ".semgrep/speech-to-text.py"
)

// The hook-handler rule file and its fixture, relative to the repository root.
const (
	hookRuleFile      = ".semgrep/hook-handlers.yml"
	hookPyFixtureFile = ".semgrep/hook-handlers.py"
)

// The walk-open rule file and its fixture, relative to the repository root.
const (
	walkRuleFile      = ".semgrep/walk-open.yml"
	walkPyFixtureFile = ".semgrep/walk-open.py"
)

// The stdin-wait rule file and its fixture, relative to the repository root.
const (
	stdinRuleFile      = ".semgrep/stdin-wait.yml"
	stdinPyFixtureFile = ".semgrep/stdin-wait.py"
)

// The exit-count rule file and its fixture, relative to the repository root.
const (
	exitCountRuleFile      = ".semgrep/exit-count.yml"
	exitCountPyFixtureFile = ".semgrep/exit-count.py"
)

// The statvfs-size rule file and its fixture, relative to the repository root.
const (
	statvfsRuleFile      = ".semgrep/statvfs-size.yml"
	statvfsPyFixtureFile = ".semgrep/statvfs-size.py"
)

// The path-run-import rule file and its fixture, relative to the repository root.
const (
	pathRunImportRuleFile      = ".semgrep/path-run-import.yml"
	pathRunImportPyFixtureFile = ".semgrep/path-run-import.py"
)

// Spec is one rule file and the gate that runs it: its command, the languages its rules are
// written for and the fixture each is proven against, and how its findings are headed. The rule
// files are separate gates so a rule is run, reported and documented with the code it guards.
type Spec struct {
	command   string
	title     string
	ruleFile  string
	languages []language
	fixtures  map[language]string
	usage     string
	// procJudge is whether the Python judge of proc-read-ends-with-process also runs (procread.go).
	procJudge bool
}

// SpeechToText is the gate for the rules in .semgrep/speech-to-text.yml.
var SpeechToText = Spec{
	command:   "qa-speech-to-text-rules",
	title:     "speech-to-text rules",
	ruleFile:  ruleFile,
	languages: []language{langJS, langPy},
	fixtures:  map[language]string{langJS: jsFixtureFile, langPy: pyFixtureFile},
	usage:     usageText,
}

// HookHandlers is the gate for the rules in .semgrep/hook-handlers.yml: code the hooks daemon
// loads (the project's handlers in .claude/hooks/handlers/).
var HookHandlers = Spec{
	command:   "qa-hook-handler-rules",
	title:     "hook handler rules",
	ruleFile:  hookRuleFile,
	languages: []language{langPy},
	fixtures:  map[language]string{langPy: hookPyFixtureFile},
	usage:     hookUsageText,
}

// WalkOpen is the gate for the rules in .semgrep/walk-open.yml: Python that opens an entry a
// directory walk found without checking it is a regular file. It also runs the judge of
// proc-read-ends-with-process (issue #797), which reads the syntax tree (procread.go).
var WalkOpen = Spec{
	command:   "qa-walk-open",
	title:     "walk-open rule",
	ruleFile:  walkRuleFile,
	languages: []language{langPy},
	fixtures:  map[language]string{langPy: walkPyFixtureFile},
	usage:     walkUsageText,
	procJudge: true,
}

// StdinWait is the gate for the rule in .semgrep/stdin-wait.yml (issue #260): Python that reads
// stdin directly instead of through helpers/stdin_text. What it leaves out (the reader itself,
// the finished plans) is the rule's own paths.exclude, with the reason beside it.
var StdinWait = Spec{
	command:   "qa-stdin-wait",
	title:     "stdin-wait rule",
	ruleFile:  stdinRuleFile,
	languages: []language{langPy},
	fixtures:  map[language]string{langPy: stdinPyFixtureFile},
	usage:     stdinUsageText,
}

// ExitCount is the gate for the rule in .semgrep/exit-count.yml (Plan 00286 Task 3.2): Python
// that hands rpm a list of arguments and reads its exit status, the number of them that failed
// (capped at 254), as a fixed code.
var ExitCount = Spec{
	command:   "qa-exit-count",
	title:     "exit-count rule",
	ruleFile:  exitCountRuleFile,
	languages: []language{langPy},
	fixtures:  map[language]string{langPy: exitCountPyFixtureFile},
	usage:     exitCountUsageText,
}

// StatvfsSize is the gate for the rule in .semgrep/statvfs-size.yml (Plan 00290, issue #657):
// Python that sizes a statvfs block count by anything but the fragment size f_frsize.
var StatvfsSize = Spec{
	command:   "qa-statvfs-size",
	title:     "statvfs-size rule",
	ruleFile:  statvfsRuleFile,
	languages: []language{langPy},
	fixtures:  map[language]string{langPy: statvfsPyFixtureFile},
	usage:     statvfsUsageText,
}

// PathRunImport is the gate for the rule in .semgrep/path-run-import.yml (issue #708): a Python
// file with a __main__ block that imports this repository's helpers or tests package before
// putting the checkout root on sys.path, so running it by path fails with ModuleNotFoundError.
var PathRunImport = Spec{
	command:   "qa-path-run-import",
	title:     "path-run-import rule",
	ruleFile:  pathRunImportRuleFile,
	languages: []language{langPy},
	fixtures:  map[language]string{langPy: pathRunImportPyFixtureFile},
	usage:     pathRunImportUsageText,
}

// The options that take a value.
const (
	flagRoot    = "--root"
	flagScripts = "--scripts"
)

// Timeouts bound each process.
const (
	versionTimeout = time.Minute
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

const usageText = `usage: qa-speech-to-text-rules [--root DIR] [--scripts DIR] [PATH...]

The rules in .semgrep/speech-to-text.yml (a model judged present without its weights, a dropdown
label that explains itself, a test timed too tightly for a loaded host) over every JavaScript
and Python file git would publish, after proving each rule against its fixture in .semgrep/.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
`

const hookUsageText = `usage: qa-hook-handler-rules [--root DIR] [--scripts DIR] [PATH...]

The rules in .semgrep/hook-handlers.yml (hook-path-resolved-against-cwd: code the hooks daemon
loads that resolves a path against the daemon's working directory; hook-regex-over-raw-command and
hook-regex-over-command-parameter: a handler that matches text against the raw Bash command line,
except through the one sanctioned judge, judge_raw_command_line of the module _raw_command_judge,
trusted by its name; hook-sanctioned-name-impostor: a function or import that borrows a name the
exemption trusts)
over every Python file git would publish, after proving each rule against its fixture in
.semgrep/. The run names the rules it proved on a "proved:" line before the verdict.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
`

const walkUsageText = `usage: qa-walk-open [--root DIR] [--scripts DIR] [PATH...]

The rules in .semgrep/walk-open.yml (Python that opens an entry a directory walk found without
checking it is a regular file, so a named pipe blocks it for ever) over every Python file git
would publish, after proving each rule against its fixture in .semgrep/; and the judge of Python
that reads a process's /proc file without taking the process's end as an answer, proven against
.semgrep/proc-read.py.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
`

const stdinUsageText = `usage: qa-stdin-wait [--root DIR] [--scripts DIR] [PATH...]

The rule in .semgrep/stdin-wait.yml (Python that reads stdin directly instead of through
helpers/stdin_text, so an open pipe that nothing writes to or closes holds it silently for ever)
over every Python file git would publish, less what the rule itself excludes, after proving the
rule against its fixture in .semgrep/.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
`

const exitCountUsageText = `usage: qa-exit-count [--root DIR] [--scripts DIR] [PATH...]

The rule in .semgrep/exit-count.yml (Python that hands rpm a list of arguments and compares its
exit status, the number of them that failed, with a fixed code such as 1 or "0 or 1") over every
Python file git would publish, after proving the rule against its fixture in .semgrep/.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
`

const statvfsUsageText = `usage: qa-statvfs-size [--root DIR] [--scripts DIR] [PATH...]

The rule in .semgrep/statvfs-size.yml (Python that sizes a statvfs block count, f_blocks, f_bfree
or f_bavail, by anything but the fragment size f_frsize, such as the I/O size f_bsize) over every
Python file git would publish, after proving the rule against its fixture in .semgrep/.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
`

const pathRunImportUsageText = `usage: qa-path-run-import [--root DIR] [--scripts DIR] [PATH...]

The rule in .semgrep/path-run-import.yml (a Python file with a __main__ block that imports this
repository's helpers or tests package before putting the checkout root on sys.path, so running it
by path fails with ModuleNotFoundError) over every Python file git would publish, after proving
the rule against its fixture in .semgrep/.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  PATH            judge these files only (relative to the root) instead of every one
  -h, --help      this text

Exit codes: 0 clean, 1 a finding or a rule that failed its fixture, 2 bad usage or the run could
not complete (semgrep missing or broken, a file handed to it not scanned).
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
			if i+1 >= len(args) {
				return opts, fmt.Errorf("%s needs a value", arg)
			}
			i++
			if arg == flagRoot {
				opts.root = args[i]
			} else {
				opts.scripts = args[i]
			}
		case len(arg) > 0 && arg[0] == '-':
			return opts, fmt.Errorf("unknown argument '%s'", arg)
		default:
			opts.paths = append(opts.paths, arg)
		}
	}
	return opts, nil
}

// failure is a run that ended early with an exit code of its own.
type failure struct {
	code ExitCode
	msg  string
}

func (f *failure) Error() string { return f.msg }

// failed is a run that ends early with exit 1: a rule that failed its proof.
func failed(format string, args ...any) error {
	return &failure{code: ExitFailed, msg: fmt.Sprintf(format, args...)}
}

// gate is one run.
type gate struct {
	spec   Spec
	env    Env
	root   string
	stdout bytes.Buffer
	// proved is each rule the fixture proved, once, sorted: the run names them before its verdict.
	proved []string
	// verdict is the exit status of a run that completed.
	verdict ExitCode
}

// Main runs the speech-to-text gate and returns the exit status.
func Main(args []string, env Env) ExitCode { return SpeechToText.Main(args, env) }

// Main runs the gate of this rule file and returns the exit status.
func (s Spec) Main(args []string, env Env) ExitCode {
	opts, err := parseArgs(args)
	if err != nil {
		return report(env, s.usage, err, true)
	}
	if opts.help {
		return write(env, s.usage)
	}
	root, err := rootpath.Root(env.Cwd, opts.root, opts.scripts)
	if err != nil {
		return report(env, s.usage, err, false)
	}
	g := &gate{spec: s, env: env, root: root}
	if err := g.run(opts.paths); err != nil {
		return report(env, s.usage, err, false)
	}
	if _, err := env.Stdout.Write(g.stdout.Bytes()); err != nil {
		return report(env, s.usage, fmt.Errorf("cannot write to stdout: %w", err), false)
	}
	return g.verdict
}

// write sends text to stdout; the status is that of the write.
func write(env Env, text string) ExitCode {
	if _, err := io.WriteString(env.Stdout, text); err != nil {
		return report(env, "", fmt.Errorf("cannot write to stdout: %w", err), false)
	}
	return ExitOK
}

// report prints an ERROR line (and the usage text, for a usage error) on stderr and returns the
// exit code of the error: that of a failure, else 2. A stderr that cannot be written to has
// nowhere left to say so; the status is the same either way.
func report(env Env, usageText string, err error, usage bool) ExitCode {
	code := ExitCannotRun
	if f, ok := errors.AsType[*failure](err); ok {
		code = f.code
	}
	text := "ERROR: " + err.Error() + "\n"
	if usage {
		text += usageText
	}
	written, werr := io.WriteString(env.Stderr, text)
	return statusAfter(written, werr, code)
}

// statusAfter is the status of a run that ended early, whether or not its explanation could be
// written.
func statusAfter(_ int, _ error, code ExitCode) ExitCode { return code }

// run is the whole check; a run that ends early is an error, one that completes sets the verdict.
func (g *gate) run(paths []string) error {
	ctx := context.Background()
	if err := g.requireSemgrep(ctx); err != nil {
		return err
	}
	rules, err := g.loadRules()
	if err != nil {
		return err
	}
	if err = g.proveRules(ctx, rules); err != nil {
		return err
	}
	if g.spec.procJudge {
		if err = g.proveProcJudge(ctx); err != nil {
			return err
		}
	}
	sets, err := g.files(paths)
	if err != nil {
		return err
	}
	kept := g.withoutExcluded(rules, sets, len(paths) > 0)
	got, err := g.scan(ctx, rules, kept)
	if err != nil {
		return err
	}
	if g.spec.procJudge && len(kept[langPy]) > 0 {
		judged, judgeErr := g.runProcJudge(ctx, kept[langPy])
		if judgeErr != nil {
			return judgeErr
		}
		for _, f := range judged {
			got.found = append(got.found, finding{path: f.path, line: f.line, rule: procRule})
		}
	}
	g.verdict = g.finish(got)
	return nil
}

// runTool runs one process with a time limit. A command that could not start or timed out is an
// error; one that ran and exited non-zero is a Result.
func (g *gate) runTool(ctx context.Context, limit time.Duration, argv ...string) (proc.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	res, err := g.env.Runner.Run(ctx, proc.Cmd{Argv: argv, Dir: g.root})
	if err != nil {
		return res, fmt.Errorf("%s: %w", argv[0], err)
	}
	if res.TimedOut {
		return res, fmt.Errorf("%s did not finish within %s", argv[0], limit)
	}
	if res.Leftover {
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
