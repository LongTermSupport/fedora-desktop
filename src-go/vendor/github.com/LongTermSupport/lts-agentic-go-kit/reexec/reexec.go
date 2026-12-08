// Package reexec runs a second real process for a package's tests: the test binary
// itself, re-run as a named helper. It is test support that sits at the module root, not under
// testkit: it imports "testing" outside a _test file, so import it from tests only. A lock held by another process,
// a holder ended by SIGKILL, a keeper and its link are each a real process that no in-process
// fake can stand in for: flock(2) belongs to an open file description, and the kernel frees it
// only when the last descriptor closes, which a process's death does.
//
// A package whose tests use Start declares
//
//	func TestMain(m *testing.M) { os.Exit(reexec.Main(m, helpers)) }
//
// with helpers naming each helper's body. A helper does its work (opens and locks a file), calls
// Ready, and returns its exit code once Ready returns. The process ends only in TestMain.
package reexec

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
)

const (
	// helperEnv names the helper a re-run test binary runs instead of its tests.
	helperEnv = "REEXEC_HELPER_MODE"
	// argsMark ends the test binary's own flags; the helper's arguments follow it.
	argsMark = "--"
	// readyWord starts the line a helper prints when it is ready, followed by its pid.
	readyWord = "ready"
	// unknownHelper is the exit code of a child asked for a helper its package does not name.
	unknownHelper = 125
)

// ExitSkip is the exit code of a helper that found its environment unable to do the one thing it
// is for: a kernel that allows a user namespace but no mount in it, as an AppArmor-restricted CI
// runner does. StartInUserNamespace then skips the test and shows what the helper said on stderr,
// as it does for a kernel that allows no user namespace at all. Only this exit is a skip; any
// other end before ready is a failure.
const ExitSkip = 77

// Helpers maps a helper's name to its body, which returns the child's exit code.
type Helpers map[string]func(h *Helper) int

// Helper is the child's side: its arguments, and the stdin it is released by.
type Helper struct {
	// Args are the arguments Start was given after the helper's name, unchanged.
	Args  []string
	stdin io.Reader
	out   io.Writer
	err   io.Writer
	// clock times the notice of a release not yet come; nil is the real clock.
	clock stdinread.Clock
	pid   int
}

// maxRelease bounds the release read: the parent writes one short line.
const maxRelease = 64

// Ready tells the parent the helper is ready (its lock taken, its file open), then waits until
// the parent releases it: stdin's end, which the parent's release (a line, then the close), its
// kill and its own end all are. The parent holds the helper as long as its test needs, so the
// wait has no bound; one still waiting after a second says so on the helper's stderr, which the
// parent shows if the helper fails.
func (h *Helper) Ready() error {
	if _, err := fmt.Fprintf(h.out, "%s %d\n", readyWord, h.pid); err != nil {
		return fmt.Errorf("reexec: tell the parent: %w", err)
	}
	if _, err := stdinread.Read(h.stdin, stdinread.Options{Prog: "reexec helper", Err: h.err, Limit: maxRelease, Clock: h.clock}); err != nil {
		return fmt.Errorf("reexec: wait for the release: %w", err)
	}
	return nil
}

// Runner is what Main needs of testing.M (a leak check may wrap it).
type Runner interface{ Run() int }

// Main is the TestMain body of a package whose tests use Start: the test binary runs its tests;
// a child started by Start runs the helper it was started for and returns its exit code.
func Main(m Runner, helpers Helpers) int {
	return mainWith(m, os.Getenv, helpers, os.Stdin, os.Stdout, os.Stderr, os.Args)
}

func mainWith(m Runner, getenv func(string) string, helpers Helpers, stdin io.Reader, out, errOut io.Writer, argv []string) int {
	name := getenv(helperEnv)
	if name == "" {
		return m.Run()
	}
	body, ok := helpers[name]
	if !ok {
		if _, err := fmt.Fprintf(errOut, "reexec: no helper %q in this package\n", name); err != nil {
			return unknownHelper
		}
		return unknownHelper
	}
	return body(&Helper{Args: argsOf(argv), stdin: stdin, out: out, err: errOut, pid: os.Getpid()})
}

// argsOf is what follows the first argsMark in argv, nil when there is none.
func argsOf(argv []string) []string {
	i := slices.Index(argv, argsMark)
	if i < 0 {
		return nil
	}
	return append([]string{}, argv[i+1:]...)
}

// Process is a running helper, held until Release or Kill. Its test's cleanup kills it if
// neither was called, so no helper outlives the test that started it.
type Process struct {
	// Pid is the helper's process id.
	Pid int

	tb    testing.TB
	stdin *os.File // the write end of the helper's stdin, its release line
	done  chan struct{}
	once  sync.Once
	end   *exitInfo
}

// exitInfo is how the helper ended: by a signal, an exit code, or a failure to run at all.
type exitInfo struct {
	code   int
	signal syscall.Signal
	err    error
	stderr string
}

// Start runs helper name in a re-run of the test binary with args, and returns once it is
// ready. Its stderr is shown if it fails.
func Start(tb testing.TB, name string, args ...string) *Process {
	tb.Helper()
	return StartFiles(tb, nil, name, args...)
}

// StartFiles is Start with files given to the helper from descriptor 3 on, in order (a socket
// the helper is to speak on, as a keeper gives its link). The caller keeps and closes its own.
func StartFiles(tb testing.TB, files []*os.File, name string, args ...string) *Process {
	tb.Helper()
	p, err := start(name, args, files, false)
	if err != nil {
		tb.Fatal(err)
	}
	return held(tb, p)
}

// StartInUserNamespace is Start with the helper as root of a new user namespace, with a mount
// namespace of its own (execx.Cmd.UserNamespace): for a test of what only a real mount shows,
// made without privilege on the host. A kernel that allows no such namespace skips the test, and
// so does a helper that ends with ExitSkip, having found the namespace unable to do its work.
func StartInUserNamespace(tb testing.TB, name string, args ...string) *Process {
	tb.Helper()
	p, err := start(name, args, nil, true)
	if errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOSPC) {
		tb.Skipf("no unprivileged user namespace here: %v", err)
	}
	if said, skip := skippedBy(err); skip {
		tb.Skipf("the user namespace here cannot do what helper %q is for: %s", name, strings.TrimSpace(said))
	}
	if err != nil {
		tb.Fatal(err)
	}
	return held(tb, p)
}

// held is p bound to tb, killed by tb's cleanup if it is still running.
func held(tb testing.TB, p *Process) *Process {
	tb.Helper()
	p.tb = tb
	tb.Cleanup(func() {
		if err := p.stop(); err != nil {
			tb.Error(err)
		}
	})
	return p
}

// Command is helper name in a re-run of the test binary with args, as a command the caller
// starts itself (a keeper's link, a session's CMD). Its helper is free-running: it never calls
// Ready, and its stdin, stdout and stderr are the caller's to give.
func Command(tb testing.TB, name string, args ...string) execx.Cmd {
	tb.Helper()
	c, err := command(name, args)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func command(name string, args []string) (execx.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return execx.Cmd{}, fmt.Errorf("reexec: find the test binary: %w", err)
	}
	return execx.Cmd{
		Name: self,
		Args: append([]string{"-test.run=^$", "-test.count=1", argsMark}, args...),
		// A -race binary sleeps a second at exit unless told not to; the parent's own race
		// options are kept.
		Env: []string{helperEnv + "=" + name, "GORACE=" + strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0")},
	}, nil
}

func start(name string, args []string, files []*os.File, userNamespace bool) (*Process, error) {
	cmd, err := command(name, args)
	if err != nil {
		return nil, err
	}
	cmd.UserNamespace = userNamespace
	given, err := dupAll(files)
	if err != nil {
		return nil, err
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("reexec: %w", err), closeAll(given))
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("reexec: %w", err), inR.Close(), inW.Close(), closeAll(given))
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Process{stdin: inW, done: make(chan struct{})}
	var errBuf strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = inR, outW, &errBuf, given
	go func() {
		defer cancel()
		res, runErr := execx.OS{}.Run(ctx, cmd)
		p.end = endOf(res, runErr, errBuf.String())
		// The child's ends close here, so a reader of its stdout sees the end even if it never
		// printed its ready line.
		p.end.err = errors.Join(p.end.err, inR.Close(), outW.Close(), closeAll(given))
		close(p.done)
	}()
	line, err := bufio.NewReader(outR).ReadString('\n')
	closeErr := outR.Close()
	if err != nil {
		<-p.done
		return nil, errors.Join(endedEarly(name, p.end), inW.Close())
	}
	if p.Pid, err = parseReady(line); err == nil {
		err = childOf(p.Pid)
	}
	if err != nil {
		// Its pid is not known, so it is ended by the runner's cancel, never by a signal sent
		// to a pid it claimed.
		cancel()
		closeErr = errors.Join(closeErr, inW.Close())
		<-p.done
		return nil, errors.Join(err, closeErr)
	}
	return p, closeErr
}

// dupAll is a copy of each file, which the run owns and closes when the child ends, so the
// caller may close its own as soon as StartFiles returns.
func dupAll(files []*os.File) ([]*os.File, error) {
	out := make([]*os.File, 0, len(files))
	for _, f := range files {
		fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("reexec: copy a file for the helper: %w", err), closeAll(out))
		}
		out = append(out, os.NewFile(uintptr(fd), f.Name()))
	}
	return out, nil
}

func closeAll(files []*os.File) error {
	var err error
	for _, f := range files {
		err = errors.Join(err, f.Close())
	}
	return err
}

// endedEarlyError is a helper's end before its ready line: it wraps the error the helper could not
// start with, and keeps how it ended, so a caller can tell a skip from a failure.
type endedEarlyError struct {
	name string
	end  *exitInfo
}

func (e *endedEarlyError) Error() string {
	if e.end.err != nil {
		return fmt.Sprintf("reexec: helper %q ended before it was ready: %v; stderr: %s", e.name, e.end.err, e.end.stderr)
	}
	return fmt.Sprintf("reexec: helper %q ended before it was ready: %s", e.name, describe(e.end))
}

func (e *endedEarlyError) Unwrap() error { return e.end.err }

// endedEarly is a helper's end before its ready line, wrapping the error it could not start with.
func endedEarly(name string, end *exitInfo) error { return &endedEarlyError{name: name, end: end} }

// skippedBy is what a helper said on stderr, and true, when err is the helper's own exit with
// ExitSkip before its ready line: not a signal and not a failure to run.
func skippedBy(err error) (string, bool) {
	e, ok := errors.AsType[*endedEarlyError](err)
	if !ok || e.end.err != nil || e.end.signal != 0 || e.end.code != ExitSkip {
		return "", false
	}
	return e.end.stderr, true
}

// childOf is nil when pid is a child of this process, the only process a helper's Kill may
// signal: 0 and -1 name whole groups, and a pid a helper printed is only its claim.
func childOf(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("reexec: pid %d is not a process", pid)
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return fmt.Errorf("reexec: read the helper's status: %w", err)
	}
	parent, err := statParent(string(stat))
	if err != nil {
		return err
	}
	if parent != os.Getpid() {
		return fmt.Errorf("reexec: pid %d is not a child of this test", pid)
	}
	return nil
}

// statParent is the parent pid in a /proc/<pid>/stat line: the field after the state, which
// follows the last ")" (the command name may hold one).
func statParent(stat string) (int, error) {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return 0, errors.New("reexec: no command name in the helper's status")
	}
	fields := strings.Fields(stat[i+1:])
	if len(fields) < 2 {
		return 0, errors.New("reexec: no parent in the helper's status")
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, fmt.Errorf("reexec: the helper's parent: %w", err)
	}
	return parent, nil
}

// endOf is how a run of the child ended.
func endOf(res execx.Result, err error, stderr string) *exitInfo {
	end := &exitInfo{code: res.ExitCode, stderr: stderr}
	if exitErr, ok := errors.AsType[*execx.ExitError](err); ok {
		end.signal = exitErr.Signal
		return end
	}
	end.err = err
	return end
}

func parseReady(line string) (int, error) {
	rest, ok := strings.CutPrefix(line, readyWord+" ")
	if ok {
		rest, ok = strings.CutSuffix(rest, "\n")
	}
	pid, err := strconv.Atoi(rest)
	if !ok || err != nil || pid <= 0 {
		return 0, fmt.Errorf("reexec: the helper's first line is %q, not its ready line", line)
	}
	return pid, nil
}

func describe(end *exitInfo) string {
	switch {
	case end.err != nil:
		return fmt.Sprintf("%v; stderr: %s", end.err, end.stderr)
	case end.signal != 0:
		return fmt.Sprintf("killed by %s; stderr: %s", unix.SignalName(end.signal), end.stderr)
	default:
		return fmt.Sprintf("exited %d; stderr: %s", end.code, end.stderr)
	}
}

// Release lets the helper finish and waits for it; an exit other than 0 fails the test.
func (p *Process) Release() {
	p.tb.Helper()
	if err := p.release(); err != nil {
		p.tb.Error(err)
	}
}

// Kill ends the helper with SIGKILL, as a crash would, and waits for it.
func (p *Process) Kill() {
	p.tb.Helper()
	if err := p.kill(); err != nil {
		p.tb.Error(err)
	}
}

func (p *Process) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *Process) release() error {
	var err error
	p.once.Do(func() {
		_, err = p.stdin.WriteString("go\n")
		err = errors.Join(err, p.stdin.Close())
	})
	<-p.done
	if err != nil {
		return fmt.Errorf("reexec: release the helper: %w", err)
	}
	if p.end.err != nil || p.end.signal != 0 || p.end.code != 0 {
		return fmt.Errorf("reexec: the helper %s", describe(p.end))
	}
	return nil
}

func (p *Process) kill() error {
	if p.ended() {
		return fmt.Errorf("reexec: the helper already ended: %s", describe(p.end))
	}
	if err := p.sigkill(); err != nil {
		return err
	}
	if p.end.signal != unix.SIGKILL {
		return fmt.Errorf("reexec: the helper was not killed: %s", describe(p.end))
	}
	return nil
}

// stop is the cleanup's end of a helper: it decides once whether the helper still runs and, if
// so, kills it and waits. How the helper ended is not judged, since the test may have ended it
// itself between any check and the signal; only that it no longer runs.
func (p *Process) stop() error {
	if p.ended() {
		return nil
	}
	return p.sigkill()
}

// sigkill sends SIGKILL, closes the release line and waits for the runner's end.
func (p *Process) sigkill() error {
	err := unix.Kill(p.Pid, unix.SIGKILL)
	// ESRCH: the child was reaped (someone else killed it) before its runner closed done, so
	// its end, read once done closes, says how it ended.
	if errors.Is(err, unix.ESRCH) {
		err = nil
	}
	p.once.Do(func() { err = errors.Join(err, p.stdin.Close()) })
	<-p.done
	if err != nil {
		return fmt.Errorf("reexec: kill the helper: %w", err)
	}
	return nil
}
