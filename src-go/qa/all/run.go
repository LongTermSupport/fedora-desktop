package all

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/qaverdict"
)

// abortPrefix opens every line qa-all prints when it ends a run without a verdict. The Python
// reader (helpers/qa_environment/verdicts.py, TOOL_ABORT) knows a run ended that way by it.
const abortPrefix = "ERROR: qa-all: "

// session is one run: the gates to run, what has failed so far, and the files it owns.
type session struct {
	env     Env
	opts    options
	root    string
	scripts string
	timeout time.Duration
	// results is where the machine report goes.
	results string
	gates   []gates.Gate
	// tableSize is how many gates the table holds; fewer run under --only or --except.
	tableSize int
	// failedGates and failedStages are the names that failed, in run order. A hard gate's
	// verdict lives in its stage line and here; a stage's in its report and here.
	failedGates  []string
	failedStages []string
	reports      []namedReport
	temps        []string
	writeErr     error
	iso          *gates.Isolation
	// target is the commit the run judges and where its verdict goes; started is when it began.
	target  qaverdict.Target
	started time.Time
}

// Main is the qa-all command: it returns the exit status. Diagnostics go to env.Stderr, the
// stage lines and the verdict to env.Stdout.
func Main(ctx context.Context, args []string, env Env) ExitCode {
	bare := &session{env: env}
	opts, err := parseArgs(args)
	if err != nil {
		bare.errf(abortPrefix+"%v\n", err)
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
		bare.errf(abortPrefix+"%v\n", err)
		return ExitCannotRun
	}
	defer s.cleanup()
	release, code, held := s.lock(ctx)
	if !held {
		return code
	}
	code = s.run(ctx)
	if err := release(); err != nil {
		s.errf(abortPrefix+"cannot release the QA lock: %v\n", err)
		return ExitCannotRun
	}
	return s.settle(code)
}

// lock takes the QA lock for the whole run; held is false when the run must end with code.
func (s *session) lock(ctx context.Context) (func() error, ExitCode, bool) {
	if s.env.Lock == nil {
		s.errf(abortPrefix + "no QA lock is wired into this command\n")
		return nil, ExitCannotRun, false
	}
	release, err := s.env.Lock(ctx, s.root, s.opts.noWait)
	if err == nil {
		return release, ExitOK, true
	}
	if ctx.Err() != nil {
		s.outf("✗ qa-all interrupted\n")
		return nil, ExitInterrupted, false
	}
	s.errf(abortPrefix+"%v\n", err)
	return nil, ExitCannotRun, false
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

// settle turns a pass into "could not run" when the verdict could not be written.
func (s *session) settle(code ExitCode) ExitCode {
	if code == ExitOK && s.writeErr != nil {
		return ExitCannotRun
	}
	return code
}

// resolvePaths settles the repository root and the scripts directory: --root, then the parent
// of --scripts, then the working directory; the scripts directory is --scripts or
// <root>/scripts.
func resolvePaths(opts options, cwd string) (string, string) {
	root := opts.root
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

// reportPath is where the machine report goes: QA_RESULTS_JSON, else the path CI uploads.
func reportPath(getenv func(string) string) string {
	if path := getenv("QA_RESULTS_JSON"); path != "" {
		return path
	}
	return defaultReportPath
}

func newSession(env Env, opts options) (*session, error) {
	if env.Umask == nil {
		return nil, errors.New("no umask control is wired into this command")
	}
	if env.Locate == nil || env.Now == nil {
		return nil, errors.New("no verdict target or clock is wired into this command")
	}
	root, scripts := resolvePaths(opts, env.Cwd)
	info, err := os.Stat(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("root %s cannot be looked at: %w", root, err)
	}
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("root %s is not a directory", root)
	}
	// Absolute, because the gates run in the root and are handed paths built from it.
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve root %s: %w", root, err)
	}
	timeout, err := parseTimeout(env.Getenv("QA_ALL_TIMEOUT"))
	if err != nil {
		return nil, err
	}
	table, err := gates.Load(filepath.Join(scripts, "qa-gates.tsv"))
	if err != nil {
		return nil, err
	}
	if err := gates.CheckScripts(root, table); err != nil {
		return nil, err
	}
	picked, err := pickGates(table, opts)
	if err != nil {
		return nil, err
	}
	return &session{env: env, opts: opts, root: root, scripts: scripts, timeout: timeout, results: reportPath(env.Getenv), gates: picked, tableSize: len(table)}, nil
}

// run is everything after the command line: clear the last report, run every gate in table
// order, write the report, give the verdict.
func (s *session) run(ctx context.Context) ExitCode {
	target, err := s.env.Locate(ctx, s.root)
	if err != nil {
		s.errf(abortPrefix+"%v\n", err)
		return ExitCannotRun
	}
	s.target, s.started = target, s.env.Now()
	// A run that ends before the report and verdict are written must not leave the last run's
	// to be read as its own.
	if err := os.Remove(s.results); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.errf(abortPrefix+"cannot clear the previous report %s: %v\n", s.results, err)
		return ExitCannotRun
	}
	// A subset is not the full run, so it neither clears nor writes the full run's verdict.
	if s.opts.subset() {
		s.errf("qa-all: %d of %d gates (%s %s); the rest run elsewhere, and this run records no verdict\n",
			len(s.gates), s.tableSize, s.opts.subsetFlag(), strings.Join(s.opts.picked, ","))
	} else if err := qaverdict.Remove(target.Path); err != nil {
		s.errf(abortPrefix+"%v\n", err)
		return ExitCannotRun
	}
	runStart := s.tick()
	for _, gate := range s.gates {
		gateStart := s.tick()
		code, stop := s.runGate(ctx, gate)
		s.timed(gate.Name, gateStart)
		if stop {
			return code
		}
	}
	if s.env.Tick != nil {
		s.errf("⏱ qa-all: %s over %d gates\n", gateTime(s.env.Tick().Sub(runStart)), len(s.gates))
	}
	return s.finish()
}

// tick reads the timing clock, or gives the zero time when the run has none.
func (s *session) tick() time.Time {
	if s.env.Tick == nil {
		return time.Time{}
	}
	return s.env.Tick()
}

// timed prints how long one gate took, from start, when the run has a timing clock.
func (s *session) timed(name string, start time.Time) {
	if s.env.Tick != nil {
		s.errf("⏱ %s: %s\n", name, gateTime(s.env.Tick().Sub(start)))
	}
}

// gateTime is a gate's time to the second, rounded up from under one: sub-second noise names no
// hot spot, and a gate that ran is never shown as taking nothing.
func gateTime(d time.Duration) string {
	return max(d.Round(time.Second), time.Second).String()
}

// runGate runs one gate by its kind. It reports whether the run must stop here: a stage that
// cannot run its tools, or an interrupt.
func (s *session) runGate(ctx context.Context, g gates.Gate) (ExitCode, bool) {
	switch g.Kind {
	case gates.KindStage:
		if code, stop := s.runStage(ctx, g); stop {
			return code, true
		}
	case gates.KindHelpers:
		s.runHelpers(ctx, g)
	case gates.KindDrift:
		s.runDrift(ctx, g)
	case gates.KindGate:
		s.runHard(ctx, g)
	}
	if ctx.Err() != nil {
		s.outf("✗ qa-all interrupted\n")
		return ExitInterrupted, true
	}
	return ExitOK, false
}

// finish writes the machine report and gives the verdict.
func (s *session) finish() ExitCode {
	failed := len(s.failedGates)+len(s.failedStages) > 0
	status := qaverdict.StatusPass
	if failed {
		status = qaverdict.StatusFail
	}
	body, totals, err := mergeReports(status, s.reports)
	if err == nil {
		err = writeReport(s.results, body)
	}
	if err != nil {
		s.errf(abortPrefix+"cannot write the report: %v\n", err)
		return ExitCannotRun
	}
	if !s.opts.subset() {
		rec := qaverdict.Record{Status: status, Commit: s.target.Commit, Started: s.started, Finished: s.env.Now()}
		if err := qaverdict.Write(s.target.Path, rec); err != nil {
			s.errf(abortPrefix+"%v\n", err)
			return ExitCannotRun
		}
	}
	if !failed {
		s.outf("✓ QA passed: %d files checked\n", totals.Total)
		return ExitOK
	}
	// The headline counts what failed first, so it never reads as a failure of nothing; the lint
	// numbers follow as what they are, the merged reports' (rule summary-count-omits-failure-source).
	s.outf("✗ QA FAILED: %s failed; %d lint errors in %d files\n", s.failedCounts(), totals.Failed, totals.Total)
	// Every gate ran, so these lists are the whole of what is broken, not the first thing that
	// happened to break.
	if n := len(s.failedGates); n > 0 {
		s.outf("  %d gate(s) failed: %s\n", n, strings.Join(s.failedGates, " "))
	}
	if n := len(s.failedStages); n > 0 {
		s.outf("  %d stage(s) failed: %s\n", n, strings.Join(s.failedStages, " "))
	}
	s.outf("  Details: jq '.failures[]' %s\n", s.results)
	return ExitFailed
}

// failedCounts is "N gate(s)", "M stage(s)" or both: every kind that failed, counted.
func (s *session) failedCounts() string {
	var parts []string
	if n := len(s.failedGates); n > 0 {
		parts = append(parts, fmt.Sprintf("%d gate(s)", n))
	}
	if n := len(s.failedStages); n > 0 {
		parts = append(parts, fmt.Sprintf("%d stage(s)", n))
	}
	return strings.Join(parts, " and ")
}

// tempFile makes an empty scratch file that cleanup removes on every exit path.
func (s *session) tempFile() (string, error) {
	f, err := os.CreateTemp("", "qa-all-")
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
			s.errf("qa-all: cannot remove %s: %v\n", path, err)
		}
	}
	s.temps = nil
}
