package metadeploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// batch is one run of the selected entries: the capture directory every unit's output is
// teed into, the rows of the summary, and the counts its verdict is made of.
type batch struct {
	env      Env
	repoRoot string
	out      term.Printer

	captureDir string
	stepsDir   string
	results    []string
	// logNames counts the single units that took each log name (see uniqueLog).
	logNames map[string]int
	// failed, skipped and unset (could not establish) count the units that fail the batch;
	// nongating counts failed triage runs, which do not fail the batch but are never reported
	// as a pass. Each result row is exactly one of a pass or one of these, and counting cannot
	// alias the way a sum of exit codes wraps at 256.
	failed, skipped, unset, nongating int
	// notHere counts the guarded entries this host does not run (M10): neither a pass nor bad.
	notHere int
	// here is, for each guard key a selected entry names, whether this host's host_vars holds it.
	here map[string]bool
	// fault is the first error that is not a unit's verdict (a log that cannot be written).
	fault error
	// passwordHost is this host's sudo needing a password; sudo is the run's one answer, held
	// only here and handed on only by a feed (issue #707). It is nil on a passwordless host, and
	// when no entry this host runs can use it.
	passwordHost bool
	sudo         *execx.Secret
}

// getSudo asks the run's one sudo password question before any unit runs, when an entry this
// host runs can use the answer: a playbook entry is handed it on its stdin, and a plan or named
// script finds sudo's credential freshly made from it. A changed-plays entry cannot be handed it
// (run.bash's batch path would write it to a file), so on its own it asks nothing here.
func (b *batch) getSudo(ctx context.Context, entries []Entry) error {
	var uses, changed bool
	for _, e := range entries {
		switch {
		case e.Guard != "" && !b.here[e.Guard]:
		case isChangedPlays(e.Name):
			changed = true
		default:
			uses = true
		}
	}
	if !uses && !changed {
		return nil
	}
	needs, err := b.env.Sudo.NeedsPassword(ctx)
	if err != nil || !needs {
		return err
	}
	b.passwordHost = true
	if !uses {
		return nil
	}
	secret, err := b.env.Sudo.Ask(ctx)
	if err != nil {
		return err
	}
	b.sudo = &secret
	b.say("sudo needs a password here: it was asked once, for the whole run.\n")
	return nil
}

// freshSudo makes sudo's cached credential anew from the run's answer (fed, never argv), so a
// plan script's plan_prime_sudo, or a script's sudo -n, finds it valid however long the batch
// has run. Without -k: -k with -v would leave the cache as it was.
func (b *batch) freshSudo(ctx context.Context) error {
	_, err := b.env.Runner.Run(ctx, execx.Cmd{Name: "sudo", Args: []string{"-S", "-p", "", "-v"}, Feed: &execx.Feed{Secret: *b.sudo}})
	if err != nil {
		return fmt.Errorf("sudo would not take the run's password to refresh its credential: %w", err)
	}
	return nil
}

func (b *batch) say(s string) { b.out.Print(b.env.Stdout, s) }

// run executes the entries. There is no confirmation prompt: running meta-deploy is the
// consent, and every unit runs with stdin from /dev/null so nothing can wait on it (a meta-deploy
// entry never prompts the owner; CLAUDE/AgentNotes.md).
func (b *batch) run(ctx context.Context, entries []Entry) term.ExitCode {
	b.captureDir = filepath.Join(b.repoRoot, "untracked", "plan-runs", "_meta-deploy", b.env.Now().Format("20060102-150405"))
	b.stepsDir = filepath.Join(b.captureDir, "owner-steps")
	// The empty first file keeps the summary's glob from ever matching nothing.
	if err := os.MkdirAll(b.stepsDir, 0o755); err != nil {
		return b.fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.stepsDir, "00000-none.txt"), nil, 0o644); err != nil {
		return b.fatal(err)
	}
	b.say(fmt.Sprintf("capturing each unit to %s\n\n", b.captureDir))
	for _, e := range entries {
		switch {
		case e.Guard != "" && !b.here[e.Guard]:
			b.notOnThisHost(e)
		case e.IsPlanFolder():
			b.planFolder(ctx, e)
		default:
			b.singleUnit(ctx, e)
		}
	}
	return b.summary()
}

// notOnThisHost records a guarded entry this host does not run: said where it would have run, and
// a summary row that names the key it lacks.
func (b *batch) notOnThisHost(e Entry) {
	_, unit := unitLabel(b.env.PlanRoot, e)
	b.say(fmt.Sprintf("\n===> %s SKIPPED — not on this host (its host_vars has no %s)\n", unit, e.Guard))
	b.results = append(b.results, fmt.Sprintf("SKIP  %s (not on this host: its host_vars has no %s)", unit, e.Guard))
	b.notHere++
}

// unitLabel is an entry's log name and the label its summary row shows.
func unitLabel(planRoot string, e Entry) (logName, unit string) {
	name := filepath.Base(e.Path)
	if e.IsPlanFolder() {
		return name, strings.TrimSpace(name + " " + strings.Join(e.Words, " "))
	}
	if strings.HasSuffix(e.Path, ".bash") && strings.HasPrefix(e.Path, planRoot+string(filepath.Separator)) {
		name = filepath.Base(filepath.Dir(e.Path)) + "-" + name
	}
	unit = name
	switch {
	case isChangedPlays(e.Name) && e.Name != changedPlays:
		// A repeated changed-plays is told apart by the name its entry was given.
		name, unit = e.Name, e.Name
	case len(e.Words) > 0:
		unit += " " + strings.Join(e.Words, " ")
	}
	return name, unit
}

func (b *batch) fatal(err error) term.ExitCode {
	var p term.Printer
	p.Print(b.env.Stderr, fmt.Sprintf("[FATAL] %s\n", err))
	return term.ExitFailure
}

// unitEnv is what every unit sees: PLAN_ASSUME_YES so a plan script's confirmation answers
// itself; RUN_BASH_OFFER_ISSUE=0 so run.bash does not hold the batch asking to file an issue;
// RUN_BASH_HEADLESS=0 so run.bash stays in desktop mode under a closed stdin, where a RUN_BASH_*
// variable would otherwise switch it to headless provisioning; and the directory a unit writes
// the owner's steps into. A playbook entry handed the run's sudo password (fed) is run.bash's
// unattended single play instead, which reads it once from that inherited descriptor (#707).
func (b *batch) unitEnv(fed bool) []string {
	mode := []string{"RUN_BASH_HEADLESS=0"}
	if fed {
		mode = []string{"RUN_BASH_HEADLESS=1", "RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/0"}
	}
	return append([]string{"PLAN_ASSUME_YES=1", "RUN_BASH_OFFER_ISSUE=0", "META_DEPLOY_OWNER_STEPS=" + b.stepsDir}, mode...)
}

// unitEnd is how a unit's run ended. failure is the runner's own verdict (its log not created, a
// start failure), judged before status; status is the unit's exit status, and means something
// only when failure is empty. leftover is the runner's note that the unit exited with a process it
// started still holding its output: the exit is the unit's own, so it is judged by status, and
// the note is shown beside the verdict rather than dropped (issue #718).
type unitEnd struct {
	failure  string
	status   int
	leftover bool
}

// leftoverNote is the summary row's word on a leftover process, empty when there was none.
func (u unitEnd) leftoverNote() string {
	if u.leftover {
		return " (left a process holding its output)"
	}
	return ""
}

// passed is whether the unit ran to an exit of its own and that exit was 0.
func (u unitEnd) passed() bool { return u.failure == "" && u.status == 0 }

// String is how a failed end is shown in a summary row: the runner's verdict, or the exit status.
func (u unitEnd) String() string {
	if u.failure != "" {
		return u.failure
	}
	return fmt.Sprintf("exit %d", u.status)
}

// exec runs one unit with its output on the terminal and in logName under the capture
// directory, and returns how it ended. A program killed by a signal is 128 plus the signal, as a
// shell reports it; one that could not start is a failure with the reason, also in the log.
func (b *batch) exec(ctx context.Context, path string, args []string, logName string, playbook bool) unitEnd {
	logFile, err := os.Create(filepath.Join(b.captureDir, logName))
	if err != nil {
		b.fault = errors.Join(b.fault, err)
		return unitEnd{failure: "its log could not be created"}
	}
	// One writer for both streams: the unit's stdout and stderr interleave as it wrote them.
	w := io.MultiWriter(b.env.Stdout, logFile)
	fed := playbook && b.sudo != nil
	// GOFLAGS and GOTOOLCHAIN are the wrapper's settings for building this command (-mod=vendor,
	// the local toolchain); a unit that builds a Go tool of the nested qa module, which has no
	// vendor/, fails with them. META_DEPLOY_PLAN_ROOT is the wrapper's hand-over, not the unit's.
	cmd := execx.Cmd{Name: path, Args: args, Env: b.unitEnv(fed), Unset: []string{"GOFLAGS", "GOTOOLCHAIN", "META_DEPLOY_PLAN_ROOT"}, Stdout: w, Stderr: w}
	if fed {
		cmd.Feed = &execx.Feed{Secret: *b.sudo}
	} else if b.sudo != nil {
		if err := b.freshSudo(ctx); err != nil {
			return b.notRun(w, logFile, err)
		}
	}
	_, runErr := b.env.Runner.Run(ctx, cmd)
	end := b.ended(filepath.Base(path), runErr, w)
	if err := logFile.Close(); err != nil {
		b.fault = errors.Join(b.fault, err)
	}
	return end
}

// notRun is a unit that was not started because what it needs could not be had: the reason in
// its log, on the terminal and in its row, which is a failure.
func (b *batch) notRun(w io.Writer, logFile *os.File, why error) unitEnd {
	b.note(w, "not run: "+why.Error())
	if err := logFile.Close(); err != nil {
		b.fault = errors.Join(b.fault, err)
	}
	return unitEnd{failure: "not run: " + why.Error()}
}

// ended is a unit's end from the runner's error: the unit's own exit status for an exit, the
// runner's verdict for anything else, with the reason written to w for a unit that could not
// start or left a process holding its output.
func (b *batch) ended(name string, runErr error, w io.Writer) unitEnd {
	exit, isExit := errors.AsType[*execx.ExitError](runErr)
	switch {
	case runErr == nil:
		return unitEnd{}
	case isExit && exit.Signal != 0:
		return unitEnd{status: 128 + int(exit.Signal)}
	case isExit:
		return unitEnd{status: exit.Code}
	case errors.Is(runErr, exec.ErrWaitDelay):
		// os/exec returns ErrWaitDelay only when the unit otherwise succeeded: it exited 0, and a
		// process it started (a desktop application a deploy reopens inherits the output) kept
		// the output open past the grace. The 0 is the unit's own; meta-deploy only stopped
		// reading, and the process runs on. M7: a pass, with the leftover said.
		b.note(w, name+" left a process holding its output")
		return unitEnd{leftover: true}
	}
	b.note(w, runErr.Error())
	return unitEnd{failure: "could not start: " + runErr.Error()}
}

// note writes one meta-deploy line into a unit's output (the terminal and its log).
func (b *batch) note(w io.Writer, line string) {
	if _, err := fmt.Fprintf(w, "meta-deploy: %s\n", line); err != nil {
		b.fault = errors.Join(b.fault, err)
	}
}

// verdict records a unit's row. The runner's failure is judged first: a unit whose log could not
// be created or that could not start fails. Exit 2 is a third verdict for an acceptance script (ACCEPTED,
// REJECTED, COULD NOT ESTABLISH): nothing failed but some check had no evidence, which still
// counts as bad because an unanswered question is not a pass. Any other unit's 2 is a failure
// (ansible-playbook exits 2 when a host failed).
func (b *batch) verdict(unit string, end unitEnd) {
	switch {
	case end.passed():
		b.results = append(b.results, "PASS  "+unit+end.leftoverNote())
	case end.failure == "" && end.status == 2 && strings.Contains(unit, "acceptance") && strings.HasSuffix(unit, ".bash"):
		b.results = append(b.results, fmt.Sprintf("UNSET %s (exit 2 — COULD NOT ESTABLISH: nothing failed, but some check had no evidence)", unit))
		b.unset++
	default:
		b.results = append(b.results, fmt.Sprintf("FAIL  %s (%s)", unit, end))
		b.failed++
	}
}

// singleUnit runs a playbook, a plan script or changed-plays: one unit, one log, one verdict.
func (b *batch) singleUnit(ctx context.Context, e Entry) {
	name, unit := unitLabel(b.env.PlanRoot, e)
	b.say(fmt.Sprintf("\n===> %s\n", unit))
	if b.passwordHost && isChangedPlays(e.Name) {
		// Issue #707: run.bash's only unattended route for a batch of plays writes the password
		// to a file, so this entry stays as it was until the owner rules.
		b.say("sudo needs a password here, and run.bash asks for the sudo password once per changed play (issue #707: the owner's choice).\n")
	}
	b.verdict(unit, b.exec(ctx, e.Path, e.Words, b.uniqueLog(name)+".log", strings.HasPrefix(e.Name, "playbooks/")))
}

// uniqueLog is name, or name-2, name-3 for a unit whose log name an earlier unit already took
// (one playbook listed twice with different arguments), so no unit's log replaces another's.
func (b *batch) uniqueLog(name string) string {
	if b.logNames == nil {
		b.logNames = map[string]int{}
	}
	b.logNames[name]++
	if n := b.logNames[name]; n > 1 {
		return fmt.Sprintf("%s-%d", name, n)
	}
	return name
}

// planFolder runs a plan's triage, deploy, triage again and acceptance.
//
// Triage brackets the deploy: some gates need the pair (a check that asks whether the deploy
// removed anything can only be answered with a before and an after), and when something fails
// the pair is the evidence. Triage is read-only and renders no verdict, so its exit status is
// recorded but does not gate the deploy.
//
// Acceptance is skipped when the deploy failed: it judges the machine's current state, so after
// a failed deploy it would judge what the last good deploy left and pass for code that never
// landed, a green verdict about something that did not happen. A skipped acceptance counts as
// bad, since exiting 0 with an unjudged plan in the batch is the same false green.
func (b *batch) planFolder(ctx context.Context, e Entry) {
	name := filepath.Base(e.Path)
	triage := filepath.Join(e.Path, "triage.bash")
	deploy := filepath.Join(e.Path, "deploy.bash")
	acceptance := filepath.Join(e.Path, "acceptance.bash")

	// Each script is looked at just before its step, so one an earlier step makes is seen.
	hasTriage := b.executable(triage)
	if hasTriage {
		b.triage(ctx, name, triage, e.Words, "before", "does not gate the deploy")
	}
	deployOK := true
	hasDeploy := b.executable(deploy)
	if hasDeploy {
		b.say(fmt.Sprintf("\n===> %s / deploy.bash\n", name))
		end := b.exec(ctx, deploy, nil, name+"-deploy.log", false)
		if end.passed() {
			b.results = append(b.results, "PASS  "+name+"/deploy.bash"+end.leftoverNote())
		} else {
			b.results = append(b.results, fmt.Sprintf("FAIL  %s/deploy.bash (%s)", name, end))
			deployOK = false
			b.failed++
		}
	}
	// Before acceptance: the gates that want a pair read it from triage's own run logs.
	if hasTriage && hasDeploy && deployOK {
		b.triage(ctx, name, triage, e.Words, "after", "does not gate acceptance")
	}
	if !b.executable(acceptance) {
		return
	}
	if !deployOK {
		b.say(fmt.Sprintf("\n===> %s / acceptance.bash SKIPPED — its deploy failed\n", name))
		b.results = append(b.results, fmt.Sprintf("SKIP  %s/acceptance.bash (deploy failed; a verdict here would judge the previous deploy)", name))
		b.skipped++
		return
	}
	b.say(fmt.Sprintf("\n===> %s / acceptance.bash\n", name))
	b.verdict(name+"/acceptance.bash", b.exec(ctx, acceptance, nil, name+"-acceptance.log", false))
}

// executable is whether path can be run; a path that cannot be looked at is recorded as the
// batch's fault, which fails it, and is not run.
func (b *batch) executable(path string) bool {
	ok, err := executable(path)
	if err != nil {
		b.fault = errors.Join(b.fault, err)
	}
	return ok
}

func (b *batch) triage(ctx context.Context, name, script string, words []string, when, why string) {
	b.say(fmt.Sprintf("\n===> %s / triage.bash (%s)\n", name, when))
	end := b.exec(ctx, script, words, fmt.Sprintf("%s-triage-%s.log", name, when), false)
	if end.passed() {
		b.results = append(b.results, fmt.Sprintf("PASS  %s/triage.bash (%s)%s", name, when, end.leftoverNote()))
		return
	}
	b.results = append(b.results, fmt.Sprintf("FAIL  %s/triage.bash (%s) (%s, non-gating: read-only, %s)", name, when, end, why))
	b.nongating++
}

// summary prints the verdict, the owner's steps last so they are not buried under the units that
// ran after them, and writes the same text to summary.txt: the agent that asked for the run
// reads the verdict itself, and the file appearing marks the whole batch as finished.
func (b *batch) summary() term.ExitCode {
	closing := b.closing()
	var sb strings.Builder
	sb.WriteString("\n==============================================================\nSummary\n==============================================================\n")
	for _, r := range b.results {
		sb.WriteString(r + "\n")
	}
	sb.WriteString("\n" + closing + "\n")
	steps, err := filepath.Glob(filepath.Join(b.stepsDir, "*.txt"))
	if err != nil {
		return b.fatal(err)
	}
	for _, f := range steps {
		info, err := os.Lstat(f)
		if err != nil {
			return b.fatal(err)
		}
		// A named pipe here would block the read for ever.
		if !info.Mode().IsRegular() {
			return b.fatal(fmt.Errorf("owner step %s is not a regular file", f))
		}
		body, err := os.ReadFile(f)
		if err != nil {
			return b.fatal(err)
		}
		sb.Write(body)
	}
	b.say(sb.String())
	if err := os.WriteFile(filepath.Join(b.captureDir, "summary.txt"), []byte(sb.String()), 0o644); err != nil {
		return b.fatal(err)
	}
	if b.fault != nil {
		return b.fatal(b.fault)
	}
	if b.bad() > 0 {
		return term.ExitFailure
	}
	return finish(&b.out)
}

// bad is the number of units that fail the batch.
func (b *batch) bad() int { return b.failed + b.skipped + b.unset }

// closing is the summary's last line: "all N units passed." when nothing failed, otherwise the
// passes and each outcome that occurred by its own count, e.g. "0 of 3 units passed; 1 failed,
// 2 skipped." An outcome with a count of zero is not named.
func (b *batch) closing() string {
	total := len(b.results)
	if b.bad()+b.nongating+b.notHere == 0 {
		return fmt.Sprintf("all %s passed.", plural(total, "unit", "units"))
	}
	var outcomes []string
	for _, o := range []struct {
		n         int
		one, many string
	}{
		{b.failed, "failed", "failed"},
		{b.skipped, "skipped", "skipped"},
		{b.unset, "could not establish", "could not establish"},
		{b.nongating, "non-gating triage run failed", "non-gating triage runs failed"},
		{b.notHere, "not on this host", "not on this host"},
	} {
		if o.n > 0 {
			outcomes = append(outcomes, plural(o.n, o.one, o.many))
		}
	}
	return fmt.Sprintf("%d of %s passed; %s.", total-b.bad()-b.nongating-b.notHere, plural(total, "unit", "units"), strings.Join(outcomes, ", "))
}

// plural is n with the singular or plural noun after it: "1 unit", "2 units", "0 units".
func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
