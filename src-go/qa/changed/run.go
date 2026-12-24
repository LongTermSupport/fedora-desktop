package changed

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/semgrepreport"
)

// landingHint closes a passing run: how a checked commit reaches a protected branch, which moves
// only to a commit GitHub CI passed on a push (rule push-without-qa-verdict).
const landingHint = "To land it, push the commit to ci/<topic>: CI's pass there lets a protected branch move (CLAUDE/QA.md#push-without-qa-verdict)."

// Main is the qa-changed command: it returns the exit status. Diagnostics go to env.Stderr,
// the plan and the report to env.Stdout.
func Main(ctx context.Context, args []string, env Env) ExitCode {
	bare := &session{env: env}
	opts, err := parseArgs(args)
	if err != nil {
		bare.errf("ERROR: %v\n", err)
		if usage, listed := errors.AsType[*usageError](err); listed && usage.listUsage {
			bare.errf("%s", usageText)
		}
		return ExitCannotRun
	}
	if opts.help {
		bare.outf("%s", usageText)
		return bare.settle(ExitOK)
	}
	s, err := newSession(env, opts)
	if err != nil {
		bare.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	defer s.cleanup()
	return s.settle(s.run(ctx))
}

// outf and errf write to the two streams, remembering the first write that failed.
func (s *session) outf(format string, args ...any) {
	s.noteWrite(fmt.Fprintf(s.env.Stdout, format, args...))
}

func (s *session) errf(format string, args ...any) {
	s.noteWrite(fmt.Fprintf(s.env.Stderr, format, args...))
}

func (s *session) noteWrite(_ int, err error) {
	if s.writeErr == nil {
		s.writeErr = err
	}
}

// settle turns a pass into "could not run" when the report could not be written.
func (s *session) settle(code ExitCode) ExitCode {
	if code == ExitOK && s.writeErr != nil {
		return ExitCannotRun
	}
	return code
}

// resolvePaths settles the repository root and the scripts directory: --root, then
// QA_CHANGED_ROOT, then the parent of the scripts directory, then the working directory; the
// scripts directory is --scripts or <root>/scripts.
func resolvePaths(opts options, getenv func(string) string, cwd string) (string, string) {
	root := opts.root
	if root == "" {
		root = getenv("QA_CHANGED_ROOT")
	}
	if root == "" && opts.scripts != "" {
		root = filepath.Dir(opts.scripts)
	}
	if root == "" {
		root = cwd
	}
	scripts := opts.scripts
	if scripts == "" {
		scripts = filepath.Join(root, "scripts")
	}
	return root, scripts
}

func newSession(env Env, opts options) (*session, error) {
	if env.Umask == nil {
		return nil, errors.New("no umask control is wired into this command")
	}
	root, scripts := resolvePaths(opts, env.Getenv, env.Cwd)
	info, err := os.Stat(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("root %s cannot be looked at: %w", root, err)
	}
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("root %s is not a directory", root)
	}
	// Absolute, because commands run in other directories (the semgrep mirror, extensions/) and
	// are handed paths built from these.
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve root %s: %w", root, err)
	}
	scripts, err = filepath.Abs(scripts)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve scripts directory %s: %w", scripts, err)
	}
	timeout, err := parseTimeout(env.Getenv("QA_CHANGED_TIMEOUT"))
	if err != nil {
		return nil, err
	}
	s := &session{env: env, opts: opts, root: root, scripts: scripts, timeout: timeout, ci: ciEnabled(env.Getenv), narrowed: map[string]int{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	s.openPasses()
	return s, nil
}

// run is everything after the command line: collect, classify, plan, preflight, execute.
func (s *session) run(ctx context.Context) ExitCode {
	if err := s.openTree(ctx); err != nil {
		s.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	if err := s.forkBase(ctx); err != nil {
		s.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	files, err := s.collect(ctx)
	if err != nil {
		s.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	if len(files.existing)+len(files.deleted) == 0 {
		if err := s.emptyDiffError(ctx); err != nil {
			s.errf("ERROR: %v\n", err)
			return ExitCannotRun
		}
		s.outf("qa-changed: no changed files (%s) — nothing to check.\n", s.describeSource())
		return ExitOK
	}
	if err := s.classify(ctx, files); err != nil {
		s.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	if err := s.selectSuites(ctx); err != nil {
		s.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	s.applySubset()
	s.printPlan()
	if s.opts.planOnly {
		return ExitOK
	}
	if s.preflight() != nil {
		return ExitCannotRun
	}
	return s.locked(ctx)
}

// applySubset narrows the plan to --only or --except: --only keeps the named checks and no
// suite, --except drops the named checks and keeps the suites, so one list given to both plans
// each check and suite once. A note says what this run left to the other half.
func (s *session) applySubset() {
	if !s.opts.subset() {
		return
	}
	var left []string
	for _, d := range checkDefs {
		if s.plan.checks[d.id] != nil && slices.Contains(s.opts.picked, d.id) == s.opts.except {
			delete(s.plan.checks, d.id)
			left = append(left, d.id)
		}
	}
	suites := 0
	if !s.opts.except {
		suites = len(s.plan.suites)
		s.plan.suites = nil
	}
	s.plan.notes = append(s.plan.notes, fmt.Sprintf("%s %s: %d planned check(s) and %d suite(s) left to the other parts of the run: %s",
		s.opts.subsetFlag(), strings.Join(s.opts.picked, ","), len(left), suites, strings.Join(left, " ")))
}

// locked runs the checks under the QA lock, so no other QA run overlaps them.
func (s *session) locked(ctx context.Context) ExitCode {
	if s.env.Lock == nil {
		s.errf("ERROR: no QA lock is wired into this command\n")
		return ExitCannotRun
	}
	release, err := s.env.Lock(ctx, s.root, s.opts.noWait)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			return s.interrupted()
		}
		s.errf("ERROR: %v\n", err)
		return ExitCannotRun
	}
	code := s.execute(ctx)
	if err := release(); err != nil {
		s.errf("ERROR: cannot release the QA lock: %v\n", err)
		return ExitCannotRun
	}
	return code
}

func (s *session) collect(ctx context.Context) (collected, error) {
	if s.opts.explicit {
		return s.collectExplicit(s.opts.files)
	}
	return s.collectGit(ctx, s.opts.base)
}

// describeSource says where the changed files came from; an explicit list never reaches the
// nothing-to-check line, because a list naming no existing file is an error.
func (s *session) describeSource() string {
	return "vs " + s.baseLabel() + ", plus untracked"
}

func (s *session) printPlan() {
	p := s.plan
	total := len(p.existing) + len(p.deleted)
	if s.opts.explicit {
		s.outf("plan: %d changed file(s) (explicit)\n", total)
	} else {
		s.outf("plan: %d changed file(s) vs %s\n", total, s.baseLabel())
	}
	for _, d := range checkDefs {
		cp := p.checks[d.id]
		switch {
		case cp == nil:
		case d.listed:
			s.outf("check %s: %s\n", d.id, strings.Join(cp.items, " "))
		default:
			s.outf("check %s\n", d.id)
		}
	}
	for _, suite := range p.suites {
		s.outf("suite %s: %s\n", suite.name, strings.Join(suite.why, "; "))
	}
	for _, f := range p.skipped {
		s.outf("skipped (excluded tree): %s\n", f)
	}
	for _, note := range p.notes {
		s.outf("note: %s\n", note)
	}
	for _, f := range p.uncovered {
		s.outf("⚠ no check validates the content of: %s\n", f)
	}
}

// pythonPlay is the fix for the tools the Python QA toolchain play installs.
const pythonPlay = "Deploy it: ansible-playbook playbooks/imports/play-python.yml"

// toolFix says how a missing tool is put right: always through the repository's IaC.
var toolFix = map[string]string{
	toolShellcheck: "Deploy it: ansible-playbook playbooks/imports/play-devtools.yml",
	toolSemgrep:    pythonPlay,
	toolRuff:       pythonPlay,
	toolPython:     pythonPlay,
	toolGitleaks:   pythonPlay,
	toolGo:         "Deploy it: ansible-playbook playbooks/imports/play-golang.yml",
	toolAnsible:    "Install ansible (sudo dnf install ansible) via the repo's IaC.",
	toolNode:       "Deploy it: ansible-playbook playbooks/imports/play-nvm-install.yml",
	toolBash:       "bash is part of the base system; this host is broken.",
	toolCurl:       "curl is part of the base system; this host is broken.",
}

// preflight checks, once and before any check runs, every tool the planned checks need; the
// first one missing is reported with how to get it and the run does not start.
func (s *session) preflight() error {
	for _, d := range checkDefs {
		cp := s.plan.checks[d.id]
		if cp == nil {
			continue
		}
		for _, tool := range d.tools {
			if tool == eslintTool {
				if err := s.preflightEslint(cp); err != nil {
					return err
				}
				continue
			}
			if err := s.env.LookPath(tool); err != nil {
				if !errors.Is(err, exec.ErrNotFound) {
					s.errf("ERROR: could not look for %s: %v\n", tool, err)
					return fmt.Errorf("could not look for %s: %w", tool, err)
				}
				s.errf("ERROR: %s not found — a planned check needs it.\n  %s\n  Do NOT install it by hand.\n", tool, toolFix[tool])
				return fmt.Errorf("%s not found: %w", tool, err)
			}
		}
	}
	return nil
}

// executableBits are the permission bits that make a file runnable by anyone.
const executableBits = 0o111

func (s *session) preflightEslint(cp *checkPlan) error {
	bin := filepath.Join(s.root, cp.rel, "node_modules", ".bin", "eslint")
	info, err := os.Stat(bin)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.errf("ERROR: eslint for %s/ cannot be looked at: %v\n", cp.rel, err)
		return fmt.Errorf("eslint for %s/ cannot be looked at: %w", cp.rel, err)
	}
	if err != nil || info.Mode()&executableBits == 0 {
		s.errf("ERROR: eslint for %s/ is not set up (cd %s && npm ci).\n", cp.rel, cp.rel)
		return errors.New("eslint is not set up")
	}
	return nil
}

// outcome is how one check ended, for the report and the verdict.
type outcome int

const (
	passed outcome = iota
	failed
	cannotRun
	timedOut
	interrupted
)

// timed runs one check under the per-check timeout. The error from the check function is a
// command that could not start or was cut short, which is a failed check carrying the reason
// (and, for a cut-short run, the output it wrote).
func (s *session) timed(ctx context.Context, gate bool, fn func(context.Context) (checkResult, error)) (checkResult, outcome) {
	cctx := ctx
	if s.timeout > 0 {
		var cancel context.CancelFunc
		cctx, cancel = context.WithTimeout(ctx, s.timeout)
		defer cancel()
	}
	res, err := fn(cctx)
	if cut, isCut := errors.AsType[*cutShortError](err); isCut && res.output == "" {
		res.output = cut.output
	}
	switch {
	case ctx.Err() != nil:
		return res, interrupted
	case errors.Is(cctx.Err(), context.DeadlineExceeded):
		return res, timedOut
	case err != nil:
		return checkResult{output: res.output + err.Error(), code: 1}, failed
	case gate && res.code == int(ExitCannotRun):
		return res, cannotRun
	case res.code != 0:
		return res, failed
	}
	return res, passed
}

// report prints one check's line and, under a failure's line, its captured output. Both go to
// stdout: a CI log merges the two streams in arrival order, so detail on stderr could land
// above its own line, under another check's (issue #660).
func (s *session) report(name, summary string, res checkResult, o outcome) {
	if o == passed {
		s.outf("✓ %s: %s\n", name, summary)
		// The Go gate's step times, so a passing run (CI's above all) shows where its time went.
		s.outf("%s%s", stageTimes(res.output), semgrepreport.ReportLines(res.output))
		return
	}
	suffix := ""
	switch o {
	case cannotRun:
		suffix = fmt.Sprintf(" — could not run (exit %d)", ExitCannotRun)
	case timedOut:
		// Cut off, the check never reached a verdict: say so, and how to get one (#625).
		suffix = " — timed out after " + s.timeout.String() +
			", so it could not judge (not a failure); run again with QA_CHANGED_TIMEOUT=0 for no limit"
	case passed, failed, interrupted:
	}
	s.outf("✗ %s: %s%s\n", name, summary, suffix)
	s.outf("%s\n", strings.TrimRight(res.output, "\n"))
}

// execute runs every planned check in order, never stopping at a failure, then the suites,
// and prints the verdict. A failed check outranks one that could not run or timed out: a check
// cut off at its limit gave no verdict, so it counts with those that could not run (#625).
func (s *session) execute(ctx context.Context) ExitCode {
	var failures, cannot []string
	record := func(name string, o outcome) {
		switch o {
		case failed:
			failures = append(failures, name)
		case cannotRun, timedOut:
			cannot = append(cannot, name)
		case passed, interrupted:
		}
	}
	for _, d := range checkDefs {
		cp := s.plan.checks[d.id]
		if cp == nil {
			continue
		}
		res, o := s.timed(ctx, d.gate, func(c context.Context) (checkResult, error) { return d.run(c, s, cp) })
		if o == interrupted {
			return s.interrupted()
		}
		s.report(d.id, s.summaryOf(d, cp), res, o)
		record(d.id, o)
	}
	for _, suite := range s.plan.suites {
		if s.runSuite(ctx, suite, record) {
			return s.interrupted()
		}
	}
	return s.verdict(failures, cannot)
}

// runSuite runs one picked suite, each of its command lines, unless a local run finds its inputs
// passed before; a suite every line of which passed is remembered. It answers whether the run
// was interrupted.
func (s *session) runSuite(ctx context.Context, suite pickedSuite, record func(string, outcome)) bool {
	key, skip := s.skipSuite(suite)
	if skip {
		return false
	}
	allPassed := true
	for _, argv := range s.suiteRuns(suite) {
		res, o := s.timed(ctx, true, func(c context.Context) (checkResult, error) {
			return s.exec(c, nil, argv.argv...)
		})
		if o == interrupted {
			return true
		}
		name, reasons := "suite "+strings.TrimPrefix(suite.name, "scripts/"), "("+strings.Join(suite.why, "; ")+")"
		if o == passed {
			o, reasons, res.output = judgeSuite(res.output, reasons, argv.rows)
		}
		s.report(name, reasons, res, o)
		record(name, o)
		allPassed = allPassed && o == passed
	}
	if allPassed {
		s.recordPass(suite, key)
	}
	return false
}

// summaryOf is a check's report summary; a semgrep gate narrowed to the changed files says so
// in place of "whole gate".
func (s *session) summaryOf(d checkDef, cp *checkPlan) string {
	for wrapper, n := range s.narrowed {
		if gateCheck[wrapper] == d.id {
			return fmt.Sprintf("%s, %d changed file(s) (CI runs it whole)", strings.TrimSuffix(d.fixed, ", whole gate"), n)
		}
	}
	return d.summaryFor(cp)
}

// gateCheck is the check id of each semgrep gate's wrapper.
var gateCheck = map[string]string{
	"qa-gh-scopes.bash":          "gh-scopes",
	"qa-find-race.bash":          "find-race",
	"qa-arch-pin.bash":           "arch-pin",
	"qa-argv-leak.bash":          "argv-leak",
	"qa-place-issued-token.bash": "place-issued-token",
	"qa-boot-hold.bash":          "boot-hold",
	"qa-gh-poll.bash":            "gh-poll",
	"qa-secret-screen.bash":      "secret-screen",
	"qa-temp-exclusive.bash":     "temp-exclusive",
	"qa-prompt-git.bash":         "prompt-git",
	"qa-notice-stack.bash":       "notice-stack",
}

// suiteRun is one command of a picked suite and the row that gives it, which judges its output.
type suiteRun struct {
	argv []string
	rows []gates.Gate
}

// suiteRuns is the commands a suite runs: one per row of qa-gates.tsv, with the arguments the row
// gives, as qa-all runs that gate. A script with no row runs bare and is judged unreadable.
func (s *session) suiteRuns(suite pickedSuite) []suiteRun {
	script := filepath.Join(s.scripts, strings.TrimPrefix(suite.name, "scripts/"))
	if len(suite.rows) == 0 {
		return []suiteRun{{argv: []string{toolBash, script}}}
	}
	runs := make([]suiteRun, 0, len(suite.rows))
	for _, row := range suite.rows {
		runs = append(runs, suiteRun{argv: slices.Concat([]string{toolBash, script}, row.Argv[1:]), rows: []gates.Gate{row}})
	}
	return runs
}

// judgeSuite settles a suite that exited 0 by each of its rows' own readers, the judge qa-all
// uses (gates.Summarise): what they read carries into the stage line; one that reports failed
// cases is a failure; anything else unreadable means the suite proved nothing and could not run.
func judgeSuite(output, reasons string, rows []gates.Gate) (outcome, string, string) {
	if len(rows) == 0 {
		return cannotRun, reasons, "the suite has no row in qa-gates.tsv to judge its output by\n" + output
	}
	summaries := make([]string, 0, len(rows))
	for _, row := range rows {
		summary, err := gates.Summarise(row, output)
		switch {
		case err == nil:
			summaries = append(summaries, summary)
		case errors.Is(err, gates.ErrFailedCases):
			return failed, reasons, "the suite " + err.Error() + "\n" + output
		default:
			return cannotRun, reasons, "the suite " + err.Error() + "\n" + output
		}
	}
	return passed, strings.Join(summaries, "; ") + " " + reasons, output
}

func (s *session) interrupted() ExitCode {
	s.outf("✗ qa-changed interrupted\n")
	return ExitInterrupted
}

func (s *session) verdict(failures, cannot []string) ExitCode {
	if n := len(s.plan.uncovered); n > 0 {
		s.outf("⚠ no check validates the content of %d changed file(s) — qa-all.bash is the only check of it\n", n)
	}
	if len(failures)+len(cannot) == 0 {
		s.outf("✓ qa-changed passed: %d changed file(s). %s\n", len(s.plan.existing)+len(s.plan.deleted), landingHint)
		return ExitOK
	}
	s.outf("✗ qa-changed FAILED: %s\n", strings.Join(orderedNames(s.plan, failures, cannot), " "))
	if len(failures) > 0 {
		return ExitFailed
	}
	return ExitCannotRun
}

// orderedNames lists the failed and could-not-run checks in the order they ran.
func orderedNames(p *plan, failures, cannot []string) []string {
	var names []string
	for _, d := range checkDefs {
		if p.checks[d.id] != nil && (slices.Contains(failures, d.id) || slices.Contains(cannot, d.id)) {
			names = append(names, d.id)
		}
	}
	for _, suite := range p.suites {
		name := "suite " + strings.TrimPrefix(suite.name, "scripts/")
		if slices.Contains(failures, name) || slices.Contains(cannot, name) {
			names = append(names, name)
		}
	}
	return names
}

// tempDir and tempFile make scratch paths that cleanup removes on every exit path.
func (s *session) tempDir() (string, error) {
	dir, err := os.MkdirTemp("", "qa-changed-")
	if err != nil {
		return "", fmt.Errorf("cannot make a scratch directory: %w", err)
	}
	s.temps = append(s.temps, dir)
	return dir, nil
}

func (s *session) tempFile() (string, error) {
	f, err := os.CreateTemp("", "qa-changed-")
	if err != nil {
		return "", fmt.Errorf("cannot make a scratch file: %w", err)
	}
	name := f.Name()
	s.temps = append(s.temps, name)
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("cannot close %s: %w", name, err)
	}
	return name, nil
}

func (s *session) cleanup() {
	for _, path := range s.temps {
		if err := os.RemoveAll(path); err != nil {
			s.errf("qa-changed: cannot remove %s: %v\n", path, err)
		}
	}
	s.temps = nil
}

// isolation is the run's gates.Isolation, built on first use, its PATH stand-ins in a scratch
// directory that cleanup removes.
func (s *session) isolation() (gates.Isolation, error) {
	if s.iso != nil {
		return *s.iso, nil
	}
	scratch, err := s.tempDir()
	if err != nil {
		return gates.Isolation{}, err
	}
	// Set once for the process, before its first command: every command inherits it.
	s.env.Umask(gates.SuiteUmask)
	iso, err := gates.NewIsolation(s.root, s.scripts, s.env.Getenv("PATH"), scratch)
	if err != nil {
		return gates.Isolation{}, fmt.Errorf("cannot isolate the checks from this machine: %w", err)
	}
	s.iso = &iso
	return iso, nil
}

// runCmd starts a command through the process seam, in gates.Isolation (suite-env-isolated),
// naming the program when it cannot start. A run the runner cut short is a *cutShortError
// whatever its exit status: a git that answered 1 before its leftover was killed said nothing.
func (s *session) runCmd(ctx context.Context, cmd proc.Cmd) (proc.Result, error) {
	iso, err := s.isolation()
	if err != nil {
		return proc.Result{}, err
	}
	res, err := s.env.Runner.Run(ctx, iso.Apply(cmd))
	if err != nil {
		return proc.Result{}, fmt.Errorf("cannot run %s: %w", cmd.Argv[0], err)
	}
	switch {
	case res.TimedOut:
		return res, &cutShortError{output: res.Stdout, verdict: cmd.Argv[0] + " did not finish within its bound (killed)"}
	case res.Leftover:
		return res, &cutShortError{output: res.Stdout, verdict: cmd.Argv[0] + " exited, but left a process running that held its output open (killed)"}
	}
	return res, nil
}

// cutShortError is a run the runner cut short. output is what the command wrote before, which a
// check's report keeps above the verdict.
type cutShortError struct {
	output, verdict string
}

func (e *cutShortError) Error() string { return e.verdict }

// checkFailedOr is a check's answer to runCmd's error: a run the runner cut short fails
// the check, with the output it wrote and the verdict; any other error is returned.
func checkFailedOr(res proc.Result, err error) (checkResult, error) {
	if cut, ok := errors.AsType[*cutShortError](err); ok {
		return checkResult{output: res.Stdout + cut.Error() + "\n", code: 1}, nil
	}
	return checkResult{}, err
}
