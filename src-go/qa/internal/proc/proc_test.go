package proc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/testchild"
)

func TestOSRunsACommandAndSplitsTheStreams(t *testing.T) {
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv: []string{"sh", "-c", "echo out; echo err >&2; exit 3"},
		Dir:  t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != 3 || res.Stdout != "out\n" || res.Stderr != "err\n" || res.TimedOut {
		t.Fatalf("got %+v", res)
	}
}

func TestOSDropsTheInheritedKeysAskedForThenAddsEnv(t *testing.T) {
	t.Setenv("QA_PROC_DROPPED", "inherited")
	t.Setenv("QA_PROC_KEPT", "inherited")
	t.Setenv("QA_PROC_REPLACED", "inherited")
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv: []string{"sh", "-c", `echo "${QA_PROC_DROPPED-unset} ${QA_PROC_KEPT-unset} ${QA_PROC_REPLACED-unset}"`},
		Drop: func(key string) bool { return key == "QA_PROC_DROPPED" || key == "QA_PROC_REPLACED" },
		Env:  []string{"QA_PROC_REPLACED=set"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "unset inherited set\n" {
		t.Fatalf("got %q, want the dropped key gone, the kept one inherited and Env added", res.Stdout)
	}
}

func TestOSFeedsTheCommandItsStandardInput(t *testing.T) {
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv:  []string{"cat"},
		Stdin: strings.NewReader("fed through stdin\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != 0 || res.Stdout != "fed through stdin\n" {
		t.Fatalf("got %+v", res)
	}
}

func TestOSMergesTheStreamsInOrderWhenAsked(t *testing.T) {
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv:  []string{"sh", "-c", "echo one; echo two >&2; echo three"},
		Merge: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stdout != "one\ntwo\nthree\n" || testchild.Stderr(res.Stderr) != "" {
		t.Fatalf("got %+v", res)
	}
}

func TestOSStreamsToTheWritersWhenGivenAndCapturesNothingThere(t *testing.T) {
	var out, errOut strings.Builder
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv:     []string{"sh", "-c", "echo out; echo err >&2; exit 4"},
		StdoutTo: &out,
		StderrTo: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "out\n" || errOut.String() != "err\n" {
		t.Fatalf("streamed %q and %q", out.String(), errOut.String())
	}
	if res.Code != 4 || res.Stdout != "" || testchild.Stderr(res.Stderr) != "" {
		t.Fatalf("a streamed stream is not also captured: %+v", res)
	}
}

func TestOSStreamsOneStreamAndCapturesTheOther(t *testing.T) {
	var out strings.Builder
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv:     []string{"sh", "-c", "echo out; echo err >&2"},
		StdoutTo: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != "out\n" || res.Stderr != "err\n" || res.Stdout != "" {
		t.Fatalf("streamed %q, got %+v", out.String(), res)
	}
}

func TestOSPassesTheExtraEnvironment(t *testing.T) {
	res, err := OS{}.Run(context.Background(), Cmd{
		Argv: []string{"sh", "-c", "printf %s \"$QA_RUN_PROBE\""},
		Env:  []string{"QA_RUN_PROBE=hello"},
	})
	if err != nil || res.Stdout != "hello" {
		t.Fatalf("got %+v, %v", res, err)
	}
}

func TestOSReportsAProgramThatCannotStart(t *testing.T) {
	if _, err := (OS{}).Run(context.Background(), Cmd{Argv: []string{"/no/such/program"}}); err == nil {
		t.Fatal("a missing program was not an error")
	}
	if _, err := (OS{}).Run(context.Background(), Cmd{}); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty argv: %v", err)
	}
}

// A program that is not on PATH is not installed; one that is there but cannot start (not
// executable, a missing interpreter) and a command that ran out of time are not.
func TestIsNotInstalledTellsAMissingProgramFromOneThatCannotStart(t *testing.T) {
	_, absentErr := (OS{}).Run(context.Background(), Cmd{Argv: []string{"qa-no-such-program-on-path"}})
	if !IsNotInstalled(absentErr) {
		t.Fatalf("a program not on PATH: %v", absentErr)
	}
	dir := t.TempDir()
	plain := dir + "/plain"
	if err := os.WriteFile(plain, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, brokenErr := (OS{}).Run(context.Background(), Cmd{Argv: []string{plain}})
	if brokenErr == nil || IsNotInstalled(brokenErr) {
		t.Fatalf("a file that cannot be executed: %v", brokenErr)
	}
	if IsNotInstalled(nil) || IsNotInstalled(errors.New("timed out")) {
		t.Fatal("an unrelated error counted as not installed")
	}
}

// gone is whether the process has ended as a whole: it has no /proc entry, or it is a zombie
// that only waits to be reaped and whose every other thread is gone. The leader's Z in stat
// alone is not that: a killed program's other threads can still be exiting, holding its files
// (issue #182; the main module's internal/procend says the same).
func gone(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return true
	}
	if err != nil {
		return false // unread is not gone: the caller's wait fails, naming the pid
	}
	var state, threads string
	for line := range strings.SplitSeq(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "State:"); ok {
			state = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(line, "Threads:"); ok {
			threads = strings.TrimSpace(v)
		}
	}
	return strings.HasPrefix(state, "Z") && threads == "1"
}

// deadlineAtLine is a context whose deadline passes when the command has written its first
// line, so no real timer races the line the test reads.
type deadlineAtLine struct {
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	out  bytes.Buffer
}

func newDeadlineAtLine() *deadlineAtLine { return &deadlineAtLine{done: make(chan struct{})} }

// Deadline is none the runner can read ahead of time: the deadline is the line.
func (*deadlineAtLine) Deadline() (time.Time, bool) { return time.Time{}, false }

func (*deadlineAtLine) Value(any) any { return nil }

func (d *deadlineAtLine) Done() <-chan struct{} { return d.done }

func (d *deadlineAtLine) Err() error {
	select {
	case <-d.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func (d *deadlineAtLine) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.out.Write(p)
	if bytes.IndexByte(d.out.Bytes(), '\n') >= 0 {
		d.once.Do(func() { close(d.done) })
	}
	return n, err
}

func (d *deadlineAtLine) written() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.out.String()
}

// The command's background child holds its output pipe, so a kill of the shell alone would
// leave it running; the process group kill ends it. The deadline passes once the child's pid
// is written, which is then watched in /proc, so the test needs no wall clock.
func TestOSKillsTheWholeProcessGroupOnTimeout(t *testing.T) {
	ctx := newDeadlineAtLine()
	res, err := OS{}.Run(ctx, Cmd{Argv: []string{"sh", "-c", "sleep 30 & echo $!; sleep 30"}, StdoutTo: ctx})
	if err != nil {
		t.Fatal(err)
	}
	if !res.TimedOut {
		t.Fatalf("not marked timed out: %+v", res)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(ctx.written()))
	if err != nil {
		t.Fatalf("the child's pid was not printed: %q", ctx.written())
	}
	const polls = 500
	for range polls {
		if gone(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the child %d outlived the timeout", pid)
}

// Issue 610: a command that itself starts a command in a group of its own (qa-lock starts go-qa
// through this runner, so go-qa gets a new group) is not reached by a kill of the first group,
// and SIGKILL gives the command no chance to pass the kill on. The timeout ends the whole tree,
// nested groups and sessions included, and Run returns only once they are gone.
func TestOSTimeoutEndsACommandStartedInAGroupOrSessionOfItsOwn(t *testing.T) {
	for name, script := range map[string]string{
		// bash's set -m gives a background job a process group of its own, as proc.OS does a nested
		// command (dash would keep it in the shell's group without a terminal). Each nested command prints its own pid, so the deadline, which passes at the
		// first line, cannot pass before it is in its group.
		"own group":   `set -m; sh -c 'echo $$; exec sleep 30' & sleep 30`,
		"own session": `setsid sh -c 'echo $$; exec sleep 30' & sleep 30`,
		// The nested command's own nested command, one level further down, in a third group.
		"grandchild in a third group": `set -m; sh -c 'set -m; sh -c "echo \$\$; exec sleep 30" & sleep 30' & sleep 30`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx := newDeadlineAtLine()
			res, err := OS{}.Run(ctx, Cmd{Argv: []string{"bash", "-c", script}, StdoutTo: ctx})
			if err != nil {
				t.Fatal(err)
			}
			if !res.TimedOut {
				t.Fatalf("not marked timed out: %+v", res)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(ctx.written()))
			if err != nil {
				t.Fatalf("the nested command's pid was not printed: %q", ctx.written())
			}
			if !gone(pid) {
				t.Fatalf("the nested command %d outlived the timeout, or Run returned before it ended", pid)
			}
		})
	}
}

// A command that exits but leaves a child holding its output pipe is not a clean run: the
// capture the command did write is kept, the leftover is reported (Leftover), and the child is
// ended rather than left running.
func TestOSKeepsTheCaptureAndReportsAChildLeftHoldingThePipe(t *testing.T) {
	res, err := OS{}.Run(context.Background(), Cmd{Argv: []string{"sh", "-c", "echo before; sleep 30 & echo $!; exit 0"}, Merge: true})
	if err != nil {
		t.Fatalf("a leftover child is a report, not a failure to run: %v", err)
	}
	if !res.Leftover || res.TimedOut || res.Code != 0 {
		t.Fatalf("want Leftover with the command's own status 0: %+v", res)
	}
	lines := strings.Fields(res.Stdout)
	if len(lines) != 2 || lines[0] != "before" {
		t.Fatalf("the capture was dropped or mangled: %q", res.Stdout)
	}
	pid, err := strconv.Atoi(lines[1])
	if err != nil {
		t.Fatalf("the child's pid was not printed: %q", res.Stdout)
	}
	const polls = 500
	for range polls {
		if gone(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the leftover child %d is still running", pid)
}

func TestOSCleanRunIsNotLeftover(t *testing.T) {
	res, err := OS{}.Run(context.Background(), Cmd{Argv: []string{"sh", "-c", "echo ok"}})
	if err != nil || res.Leftover {
		t.Fatalf("%+v, %v", res, err)
	}
}

func TestOSCancelledIsNotATimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := OS{}.Run(ctx, Cmd{Argv: []string{"sleep", "30"}})
	if err == nil && res.TimedOut {
		t.Fatalf("a cancel was reported as a timeout: %+v", res)
	}
}
