// Package ghscopes is the gh-scope-outside-ssot gate: the semgrep rule in .semgrep/gh-scopes.yml,
// proven against its fixture, applied to every file git would publish, with a refusal to pass over
// any file the analyser did not read. semgrep is the engine (the rule is data); this package owns
// what is scanned, the proof the rule still works and the judgement of what semgrep reports. The
// specification is the plan's SPEC-qa-gh-scopes.md.
//
// The same engine, given its FindRace spec, is the find-race-negated-stat-test gate over
// .semgrep/find-race.yml, given its ArchPin spec the arch-pinned-artefact gate over
// .semgrep/arch-pin.yml, and given its ArgvLeak spec the secret-in-argv gate over
// .semgrep/argv-leak.yml, and given its PlaceIssuedToken spec the token-bundle-into-place-issued
// gate over .semgrep/place-issued-token.yml, given its BootHold spec the
// unit-holds-boot-target gate over .semgrep/boot-hold.yml, given its GHPoll spec the
// github-poll-too-often gate over .semgrep/gh-poll.yml, and given its SecretScreen spec the
// secret-on-normal-screen gate over .semgrep/secret-screen.yml, and given its TempExclusive spec
// the temp-not-exclusive gate over .semgrep/temp-exclusive.yml, and given its PromptGit spec the
// host-prompt-git-unhardened gate over .semgrep/prompt-git.yml, and given its NoticeStack spec
// the repeated-notice-stacks gate over .semgrep/notice-stack.yml: one rule file, every published
// file, the same proofs (for a rule file written for several languages, one fixture each).
package ghscopes

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootargs"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/rootpath"
)

// ExitCode is the status qa-gh-scopes exits with.
type ExitCode int

// The statuses callers read: 0 clean, 1 a finding or a rule that fails its fixture, 2 the run
// could not complete.
const (
	ExitOK        ExitCode = 0
	ExitFailed    ExitCode = 1
	ExitCannotRun ExitCode = 2
)

// The gh-scopes rule and its fixture, relative to the repository root, and the rule's name in the
// output.
const (
	ruleFile    = ".semgrep/gh-scopes.yml"
	fixtureFile = ".semgrep/gh-scopes.fixture"
	ruleName    = "gh-scope-outside-ssot"
)

// Spec is one generic rule file and the gate that runs it over every published file: its short
// name (the heading of a skip warning), the rule file and fixture, the rule's identifier, what a
// finding line says the line does, and the usage text.
type Spec struct {
	short       string
	ruleFile    string
	fixtureFile string
	ruleName    string
	finding     string
	usage       string
	// moreFixtures are the further fixtures of a rule file written for more than one
	// language, one per language, each proven as the first is.
	moreFixtures []string
	// stillScans names the rows of scripts/qa-trees.tsv this gate scans all the same. Only
	// `.semgrep`, for gh-scopes, find-race and arch-pin: they scanned the other rules and
	// fixtures before the table governed them, and narrowing a gate is the owner's call (Q18 of
	// issue #217, accept the narrowing or keep the coverage; pending). Each still drops its own
	// rule and fixture by its paths.exclude. TestOnlySemgrepIsStillScanned holds the list.
	stillScans []string
	// stillScansFiles names single published files inside an excluded row of
	// scripts/qa-trees.tsv that this gate reads all the same, leaving the rest of the row out:
	// ccyProjectFiles for every gate, and .claude/ccy/Dockerfile for arch-pin. One the table does
	// not keep out, or that git does not publish, is exit 2;
	// TestTheStillScannedFilesAreTheCCYProjectFiles holds the lists.
	stillScansFiles []string
	// ownRules are the further rules of the rule file that have their own class and their own
	// section in CLAUDE/QA.md: a finding of one is named by its own rule and summed apart. A
	// finding of any other rule in the file is reported under ruleName, the family it belongs to.
	ownRules []ownRule
}

// ownRule is a rule of a gate's rule file that is reported under its own name.
type ownRule struct {
	name    string
	finding string
}

// semgrepTree is the rule and fixture tree of scripts/qa-trees.tsv, the one row a gate may still
// scan (Spec.stillScans).
const semgrepTree = ".semgrep"

// ccyProjectFiles is this project's own config inside .claude/ccy, a row scripts/qa-trees.tsv
// keeps out of every gate for the CCY runtime tree and the daemon-deployed supervisor: every gate
// of this engine reads every file kind, so each still reads these (issue #412).
var ccyProjectFiles = []string{".claude/ccy/.gitignore", ".claude/ccy/ccy.env", ".claude/ccy/ccy.env.local.dist", ".claude/ccy/mounts"}

// StillScannedFiles is a copy of the files inside an excluded row of scripts/qa-trees.tsv that
// the gate reads all the same.
func (s Spec) StillScannedFiles() []string {
	return slices.Clone(s.stillScansFiles)
}

// GHScopes is the gate for names that belong elsewhere: gh-scope-outside-ssot, and
// owner-question-number.
var GHScopes = Spec{
	short:           "gh-scopes",
	ruleFile:        ruleFile,
	fixtureFile:     fixtureFile,
	ruleName:        ruleName,
	finding:         "name a GitHub scope outside vars/github-required-scopes.yml",
	usage:           usageText,
	stillScans:      []string{semgrepTree},
	stillScansFiles: ccyProjectFiles,
	ownRules:        []ownRule{{name: "owner-question-number", finding: "cite a decision by the number of a question in a private room"}},
}

// FindRace is the find-race-negated-stat-test gate (issue #152), and find-owner-uid-only's.
var FindRace = Spec{
	short:           "find-race",
	ruleFile:        ".semgrep/find-race.yml",
	fixtureFile:     ".semgrep/find-race.fixture",
	ruleName:        "find-race-negated-stat-test",
	finding:         "run find -ignore_readdir_race with a negated stat test",
	usage:           findRaceUsageText,
	stillScans:      []string{semgrepTree},
	stillScansFiles: ccyProjectFiles,
	// Issue #563.
	ownRules: []ownRule{{name: "find-owner-uid-only", finding: "judge a file's owner by its uid and never its gid"}},
}

// ArchPin is the arch-pinned-artefact gate (Plan 00243).
var ArchPin = Spec{
	short:       "arch-pin",
	ruleFile:    ".semgrep/arch-pin.yml",
	fixtureFile: ".semgrep/arch-pin.fixture",
	ruleName:    "arch-pinned-artefact",
	finding:     "fix a download, package or image to one CPU architecture",
	usage:       archPinUsageText,
	stillScans:  []string{semgrepTree},
	// This project's own image Dockerfile beside its config: the rest of .claude/ccy stays out.
	stillScansFiles: slices.Concat([]string{".claude/ccy/Dockerfile"}, ccyProjectFiles),
}

// ArgvLeak is the secret-in-argv gate (issue #220). Its fixture is YAML so that the rule
// file's Ansible rule reads it too.
var ArgvLeak = Spec{
	short:           "secret-in-argv",
	ruleFile:        ".semgrep/argv-leak.yml",
	fixtureFile:     ".semgrep/argv-leak.fixture.yml",
	ruleName:        "secret-in-argv",
	finding:         "put a secret on a command line",
	usage:           argvLeakUsageText,
	stillScansFiles: ccyProjectFiles,
}

// PlaceIssuedToken is the token-bundle-into-place-issued gate (issue #248).
var PlaceIssuedToken = Spec{
	short:           "place-issued-token",
	ruleFile:        ".semgrep/place-issued-token.yml",
	fixtureFile:     ".semgrep/place-issued-token.fixture",
	ruleName:        "token-bundle-into-place-issued",
	finding:         "pipe a token bundle into seat place-issued",
	usage:           placeIssuedUsageText,
	stillScansFiles: ccyProjectFiles,
}

// BootHold is the unit-holds-boot-target gate (issue #263).
var BootHold = Spec{
	short:           "boot-hold",
	ruleFile:        ".semgrep/boot-hold.yml",
	fixtureFile:     ".semgrep/boot-hold.fixture",
	ruleName:        "unit-holds-boot-target",
	finding:         "write a unit whose long start holds the boot target that wants it",
	usage:           bootHoldUsageText,
	stillScansFiles: ccyProjectFiles,
	// fedora-desktop#635.
	ownRules: []ownRule{{name: "unit-local-bin-off-path", finding: "run a command from ~/.local/bin in a unit whose PATH does not hold that directory"}},
}

// GHPoll is the github-poll-too-often gate: no script or recipe asks GitHub for a run's state
// more often than once a minute.
var GHPoll = Spec{
	short:           "gh-poll",
	ruleFile:        ".semgrep/gh-poll.yml",
	fixtureFile:     ".semgrep/gh-poll.fixture",
	ruleName:        "github-poll-too-often",
	finding:         "poll GitHub more often than once a minute",
	usage:           ghPollUsageText,
	stillScansFiles: ccyProjectFiles,
	ownRules: []ownRule{
		{name: "github-runs-filtered-lookup", finding: "look up a run with a filter GitHub's runs list does not apply"},
		{name: "ci-fetch-unbounded", finding: "download in a CI file with no retry or no bound on the whole transfer"},
	},
}

// SecretScreen is the secret-on-normal-screen gate (issues #255 and #261): shell, Python and
// Ansible rules in one file, each proven against the fixture in its own language.
var SecretScreen = Spec{
	short:           "secret-screen",
	ruleFile:        ".semgrep/secret-screen.yml",
	fixtureFile:     ".semgrep/secret-screen.bash",
	moreFixtures:    []string{".semgrep/secret-screen.py", ".semgrep/secret-screen.fixture.yml"},
	ruleName:        "secret-on-normal-screen",
	finding:         "write a secret to the terminal's normal screen",
	usage:           secretScreenUsageText,
	stillScansFiles: ccyProjectFiles,
}

// TempExclusive is the temp-not-exclusive gate (Plan 00265 R36): shell and Python rules in one
// file, each proven against the fixture in its own language; Go's half is the analyzer
// project_temp_not_exclusive.
var TempExclusive = Spec{
	short:           "temp-exclusive",
	ruleFile:        ".semgrep/temp-exclusive.yml",
	fixtureFile:     ".semgrep/temp-exclusive.fixture",
	moreFixtures:    []string{".semgrep/temp-exclusive.py"},
	ruleName:        "temp-not-exclusive",
	finding:         "create a temporary without an exclusive create and rename it into place",
	usage:           tempExclusiveUsageText,
	stillScansFiles: ccyProjectFiles,
	// Issue #787: the same two languages, another class of working directory.
	ownRules: []ownRule{{name: "suite-dir-in-scratch", finding: "make a test's directory in untracked/scratch"}},
}

// PromptGit is the host-prompt-git-unhardened gate (Plan 00266 review 4, issue #445): no shell
// prompt runs git of its own on the host but through the hardened hook.
var PromptGit = Spec{
	short:           "prompt-git",
	ruleFile:        ".semgrep/prompt-git.yml",
	fixtureFile:     ".semgrep/prompt-git.fixture",
	ruleName:        "host-prompt-git-unhardened",
	finding:         "give a shell prompt a git that is not hardened",
	usage:           promptGitUsageText,
	stillScansFiles: ccyProjectFiles,
}

// NoticeStack is the repeated-notice-stacks gate (issue #565): a unit started again and again
// replaces its desktop notice instead of stacking a new one each run.
var NoticeStack = Spec{
	short:           "notice-stack",
	ruleFile:        ".semgrep/notice-stack.yml",
	fixtureFile:     ".semgrep/notice-stack.fixture",
	ruleName:        "repeated-notice-stacks",
	finding:         "send a new desktop notice from a unit started again and again",
	usage:           noticeStackUsageText,
	stillScansFiles: ccyProjectFiles,
}

// Timeouts bound each process.
const (
	versionTimeout = time.Minute
	gitTimeout     = 2 * time.Minute
	semgrepTimeout = 15 * time.Minute
)

// Env is everything the command touches outside the repository tree: the two streams, the
// working directory and the process seam.
type Env struct {
	Stdout, Stderr io.Writer
	// Cwd is the default root when neither --root nor --scripts is given.
	Cwd string
	// Runner starts git and semgrep.
	Runner proc.Runner
}

const usageText = `usage: qa-gh-scopes [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rules in .semgrep/gh-scopes.yml (a GitHub OAuth scope named outside
vars/github-required-scopes.yml; a decision cited by the number of a question in a private room,
which does not cover CLAUDE/Plan) to every file git would publish, after proving the rules against
their fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const findRaceUsageText = `usage: qa-find-race [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rules in .semgrep/find-race.yml (find -ignore_readdir_race with a negated
stat test, which matches an entry that vanished during the walk; and a find that judges a file's
owner by its uid and never its gid) to every file git would publish, after proving the rules
against their fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const archPinUsageText = `usage: qa-arch-pin [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rule in .semgrep/arch-pin.yml (a download, package or image fixed to one
CPU architecture, with no selection by the architecture the build or host runs on) to every
file git would publish, after proving the rule against its fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const argvLeakUsageText = `usage: qa-argv-leak [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rules in .semgrep/argv-leak.yml (a passphrase, password or other
secret on a process's command line, or rendered by Ansible into one) to every file git would
publish, after proving the rules against their fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const placeIssuedUsageText = `usage: qa-place-issued-token [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rule in .semgrep/place-issued-token.yml (a bundle issued with --credential
token piped into teamchat seat place-issued, which places only a pool seat's password) to every
file git would publish, after proving the rule against its fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const ghPollUsageText = `usage: qa-gh-poll [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rule in .semgrep/gh-poll.yml (gh's run or checks watcher with no interval
of 60 seconds or more, so GitHub is asked every 3 seconds) to every file git would publish,
after proving the rule against its fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const bootHoldUsageText = `usage: qa-boot-hold [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rule in .semgrep/boot-hold.yml (a systemd unit wanted by a boot target
whose declared start is longer than 90 s and that is not ordered after that target, so the
target waits for it), and its second rule, unit-local-bin-off-path (a unit that runs a command
from ~/.local/bin without that directory on its PATH), to every file git would publish, after
proving the rules against their fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const secretScreenUsageText = `usage: qa-secret-screen [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rules in .semgrep/secret-screen.yml (a password, token or other secret
written to a terminal's normal screen, where its scrollback and tmux history keep it: shell,
Python and Ansible) to every file git would publish, after proving the rules against their
fixtures, one per language.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const tempExclusiveUsageText = `usage: qa-temp-exclusive [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rules in .semgrep/temp-exclusive.yml (a temporary created without an
exclusive create, under a name such as <file>.tmp.<pid>, and renamed into place, so a link
planted at the name is followed; a test's directory made in untracked/scratch: shell and
Python) to every file git would publish, after proving the rules against their fixtures, one
per language.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const promptGitUsageText = `usage: qa-prompt-git [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rule in .semgrep/prompt-git.yml (a shell prompt that runs git on the host
unhardened: bash-git-prompt's gitprompt.sh sourced without the hardened hook on the next line,
git's own prompt helper, or a PS1 that runs git) to every file git would publish, after proving the rule
against its fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

const noticeStackUsageText = `usage: qa-notice-stack [--root DIR] [--scripts DIR] [-- FILE...]

Applies the semgrep rule in .semgrep/notice-stack.yml (a systemd unit with a start limit or a
restart that runs notify-send without --replace-id, so each run stacks a new notice) to every
file git would publish, after proving the rule against its fixture.

  --root DIR      the repository root (default: the parent of --scripts, else the current directory)
  --scripts DIR   the scripts directory; the root is its parent
  -h, --help      this text
  -- FILE...      scan only these repository-relative files, not the tree (qa-changed's
                  local run names the changed files); none in scope is a pass

Exit codes: 0 clean, 1 a finding, 2 bad usage or the run could not complete.
`

// options is the parsed command line.
type options struct {
	root    string
	scripts string
	// named are the files after --, when there is a --: the run scans them, not the tree.
	named []string
	help  bool
	// narrowed is whether a -- was given, even with no file after it.
	narrowed bool
}

// namedSeparator ends the flags; what follows are the files to scan instead of the whole tree
// (qa-changed names the changed files, so a local run reads those alone).
const namedSeparator = "--"

// parseArgs reads the command line; anything unknown is a usage error. A named file must be
// repository-relative and stay inside the root.
func parseArgs(args []string) (options, error) {
	head, named, narrowed := args, []string(nil), false
	if i := slices.Index(args, namedSeparator); i >= 0 {
		head, named, narrowed = args[:i], args[i+1:], true
	}
	parsed, err := rootargs.Strict(head)
	if err != nil {
		return options{}, err
	}
	for _, rel := range named {
		if !filepath.IsLocal(rel) {
			return options{}, fmt.Errorf("named file %q is not a repository-relative path inside the root", rel)
		}
	}
	return options{help: parsed.Help, root: parsed.Root, scripts: parsed.Scripts, named: named, narrowed: narrowed}, nil
}

// gate is one run.
type gate struct {
	env    Env
	spec   Spec
	root   string
	named  []string
	stdout bytes.Buffer
	// narrowed is a run over the named files only.
	narrowed bool
}

// Main runs the gh-scopes gate and returns the exit status.
func Main(args []string, env Env) ExitCode { return GHScopes.Main(args, env) }

// Main runs the gate of this rule file and returns the exit status.
func (s Spec) Main(args []string, env Env) ExitCode {
	opts, err := parseArgs(args)
	if err != nil {
		return s.fail(env, err, true)
	}
	if opts.help {
		return s.write(env, s.usage)
	}
	root, err := rootpath.Root(env.Cwd, opts.root, opts.scripts)
	if err != nil {
		return s.fail(env, err, false)
	}
	g := &gate{spec: s, env: env, root: root, named: opts.named, narrowed: opts.narrowed}
	verdict, err := g.run()
	if err != nil {
		s.fail(env, err, false)
		return verdict
	}
	if _, err := env.Stdout.Write(g.stdout.Bytes()); err != nil {
		return s.fail(env, fmt.Errorf("cannot write to stdout: %w", err), false)
	}
	return verdict
}

// write sends text to stdout; the status is that of the write.
func (s Spec) write(env Env, text string) ExitCode {
	if _, err := io.WriteString(env.Stdout, text); err != nil {
		return s.fail(env, fmt.Errorf("cannot write to stdout: %w", err), false)
	}
	return ExitOK
}

// fail prints an ERROR line (and the usage, for a usage error) on stderr. A stderr that cannot
// be written to has nowhere left to say so; the status is the same either way.
func (s Spec) fail(env Env, err error, usage bool) ExitCode {
	text := "ERROR: " + err.Error() + "\n"
	if usage {
		text += s.usage
	}
	return statusAfter(io.WriteString(env.Stderr, text))
}

// fixtures is every fixture of the rule file, the first first.
func (s Spec) fixtures() []string { return append([]string{s.fixtureFile}, s.moreFixtures...) }

// statusAfter is the status of a run that could not complete, whether or not its explanation
// could be written.
func statusAfter(int, error) ExitCode { return ExitCannotRun }

// path returns the absolute path of a file under the root.
func (g *gate) path(rel string) string { return filepath.Join(g.root, filepath.FromSlash(rel)) }

// run is the whole check; an error is a run that stopped, with the status it stops at.
func (g *gate) run() (ExitCode, error) {
	ctx := context.Background()
	if err := g.requireSemgrep(ctx); err != nil {
		return ExitCannotRun, err
	}
	within, err := g.loadScope()
	if err != nil {
		return ExitCannotRun, err
	}
	if code, proveErr := g.proveRule(ctx); proveErr != nil {
		return code, proveErr
	}
	files, err := g.handOver(ctx, within)
	if err != nil {
		return ExitCannotRun, err
	}
	if g.narrowed && len(files) == 0 {
		fmt.Fprintf(&g.stdout, "passed: 0 failed: 0 (none of the %d named file(s) is one this gate reads)\n", len(g.named))
		return ExitOK, nil
	}
	rep, err := g.scan(ctx, files)
	if err != nil {
		return ExitCannotRun, err
	}
	return g.judge(files, within.rule, rep)
}

// runTool runs one process with a time limit. A command that could not start or timed out is an
// error; one that ran and exited non-zero is a Result.
func (g *gate) runTool(ctx context.Context, limit time.Duration, cmd proc.Cmd) (proc.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	res, err := g.env.Runner.Run(ctx, cmd)
	if err != nil {
		return res, fmt.Errorf("%s: %w", cmd.Argv[0], err)
	}
	if res.TimedOut {
		return res, fmt.Errorf("%s did not finish within %s", cmd.Argv[0], limit)
	}
	if res.Leftover {
		return res, fmt.Errorf("%s left a process holding its output open", cmd.Argv[0])
	}
	return res, nil
}
