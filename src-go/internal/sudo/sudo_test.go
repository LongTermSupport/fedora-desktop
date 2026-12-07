package sudo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The two root-owned programs these tests run, by absolute path as a sudoers rule matches them.
const (
	rootTool      = "/usr/local/bin/root-tool"
	rootInstaller = "/usr/local/sbin/root-installer"
)

func newSudo(f *execx.Fake, tty bool) *Sudo {
	return &Sudo{
		Runner: f,
		Term: &term.Term{
			Err:        &bytes.Buffer{},
			IsTerminal: func(any) bool { return tty },
			Getenv:     func(string) string { return "" },
		},
		Stdin:   strings.NewReader(""),
		Stdout:  &bytes.Buffer{},
		OpenTTY: fakeTTY(tty),
	}
}

// fakeTTY is the seam for /dev/tty: openable or not.
func fakeTTY(openable bool) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) {
		if !openable {
			return nil, errors.New("open /dev/tty: no such device or address")
		}
		return io.NopCloser(strings.NewReader("")), nil
	}
}

// said is what the Sudo wrote to its terminal.
func said(s *Sudo) string {
	buf, ok := s.Term.Err.(*bytes.Buffer)
	if !ok {
		return "not a buffer"
	}
	return buf.String()
}

func TestReadyCachedCredentialAsksNothing(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Why."); err != nil {
		t.Fatal(err)
	}
	if said(s) != "" || len(f.Calls()) != 1 {
		t.Errorf("said %q, calls %v", said(s), f.Calls())
	}
}

// sudo -v needs authentication unless every sudoers entry is NOPASSWD, so on a host with some
// NOPASSWD entries "-n -v" fails while "-n true" runs. That host needs no prompt.
func TestReadyNoPasswordRootWithoutPromptWhenDashVFails(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{Stderr: []byte("sudo: a password is required\n"), ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Why."); err != nil {
		t.Fatal(err)
	}
	if said(s) != "" || f.Called("sudo -v") {
		t.Errorf("prompted: said %q, calls %v", said(s), f.Calls())
	}
}

func TestReadyCachedCredentialDoesNotProbeTrue(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Why."); err != nil {
		t.Fatal(err)
	}
	if f.Called("sudo -n true") {
		t.Error("probed sudo -n true after -n -v succeeded")
	}
}

func TestReadyNoTerminalRefusesWithProbe(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{Stderr: []byte("sudo: a password is required\n"), ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
	s := newSudo(f, false)
	err := s.Ready(context.Background(), "Backing up.")
	if !errors.Is(err, ErrNotReady) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "sudo -n -v: sudo exited 1: sudo: a password is required; sudo -n true: sudo exited 1") {
		t.Errorf("the probes' failures are not carried: %v", err)
	}
	want := "ERROR: Backing up. That needs sudo, and with no terminal there is nowhere to ask for your password (sudo said: sudo: a password is required). Run sudo -v first.\n"
	if said(s) != want {
		t.Errorf("got %q", said(s))
	}
	if f.Called("sudo -v") {
		t.Error("asked for a password with no terminal")
	}
}

func TestReadyAsksOnTerminal(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-v"}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Removing."); err != nil {
		t.Fatal(err)
	}
	want := "\n\x1b[1mRemoving.\x1b[0m\nsudo asks for your login password.\n"
	if said(s) != want {
		t.Errorf("got %q", said(s))
	}
	c := f.Calls()[2]
	if c.Line() != "sudo -v" || c.Stdin != s.Stdin || c.Stderr != s.Term.Err {
		t.Errorf("sudo -v not attached to the terminal: %+v", c)
	}
}

func TestReadyRefusedPassword(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-v"}, execx.Result{ExitCode: 1})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "x"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(said(s), "ERROR:\x1b[0m sudo was not given your password (three wrong tries, or cancelled).") {
		t.Errorf("got %q", said(s))
	}
}

func TestAsRootRunsSudoN(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", rootTool, "list", "alpha"}, execx.Result{Stdout: []byte("member\n")})
	out, err := newSudo(f, true).AsRoot(context.Background(), rootTool, "list", "alpha")
	if err != nil || out != "member\n" {
		t.Fatalf("out %q err %v", out, err)
	}
}

func TestAsRootPasswordWanted(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte("sudo: a password is required\n"), ExitCode: 1})
	s := newSudo(f, true)
	out, err := s.AsRoot(context.Background(), rootTool, "list", "alpha")
	if !errors.Is(err, ErrNeedsPassword) || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if said(s) != "" {
		t.Errorf("printed %q", said(s))
	}
}

func TestAsRootOtherSudoFailuresAreNotAPasswordRequest(t *testing.T) {
	for _, said1 := range []string{
		"sudo: /usr/local/bin/agent-bus: command not found\n",
		"sudo: unable to resolve host box: Name or service not known\nsudo: PAM account management error\n",
		"sudo: sorry, you are not allowed to execute '/x' as root on box.\n",
	} {
		f := &execx.Fake{}
		f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte(said1), ExitCode: 1})
		s := newSudo(f, true)
		out, err := s.AsRoot(context.Background(), rootTool, "list")
		var exitErr *execx.ExitError
		if errors.Is(err, ErrNeedsPassword) || !errors.As(err, &exitErr) || out != "" {
			t.Errorf("%q: out %q err %v", said1, out, err)
		}
		if said(s) != said1 {
			t.Errorf("%q: stderr copied as %q", said1, said(s))
		}
	}
}

func TestAsRootPasswordRequiredBehindAnotherSudoWarning(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte("sudo: unable to resolve host box\nsudo: a password is required\n"), ExitCode: 1})
	if _, err := newSudo(f, true).AsRoot(context.Background(), rootTool); !errors.Is(err, ErrNeedsPassword) {
		t.Fatalf("got %v", err)
	}
}

func TestAsRootACommandThatMentionsAPasswordItselfIsNotSudoAsking(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte("agent-bus: a password is required for this team\n"), ExitCode: 1})
	if _, err := newSudo(f, true).AsRoot(context.Background(), rootTool); errors.Is(err, ErrNeedsPassword) {
		t.Fatal("the command's own words were taken for sudo's")
	}
}

func TestAsRootCommandFailureCopiesStderr(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte("agent-bus: no such team\n"), ExitCode: 1})
	s := newSudo(f, true)
	out, err := s.AsRoot(context.Background(), rootTool, "list", "zzz")
	var exitErr *execx.ExitError
	if !errors.As(err, &exitErr) || errors.Is(err, ErrNeedsPassword) || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if said(s) != "agent-bus: no such team\n" {
		t.Errorf("stderr %q", said(s))
	}
}

func TestAsRootOtherExitCodeIsFailure(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{Stderr: []byte("sudo: boom\n"), ExitCode: 2})
	out, err := newSudo(f, true).AsRoot(context.Background(), rootInstaller)
	if errors.Is(err, ErrNeedsPassword) || err == nil || out != "" {
		t.Fatalf("exit 2 is a failure, got out %q err %v", out, err)
	}
}

func TestAsRootCouldNotStart(t *testing.T) {
	out, err := newSudo(&execx.Fake{}, true).AsRoot(context.Background(), rootTool)
	if !errors.Is(err, execx.ErrUnexpected) || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
}

func TestRunAfterReadyUsesSudoN(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", rootInstaller}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Run(context.Background(), rootInstaller, "backup"); err != nil {
		t.Fatal(err)
	}
	c := f.Calls()[0]
	if c.Line() != "sudo -n "+rootInstaller+" backup" || c.Stdout != s.Stdout || c.Stdout == s.Term.Err || c.Stderr != s.Term.Err {
		t.Errorf("got %+v", c)
	}
}

func TestRunStreamsRootStdoutToStdoutNotTheTerminal(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", rootInstaller}, execx.Result{Stdout: []byte("CHANGED\tbacked up\n")})
	s := newSudo(f, true)
	if err := s.Run(context.Background(), rootInstaller, "backup-now"); err != nil {
		t.Fatal(err)
	}
	out, ok := s.Stdout.(*bytes.Buffer)
	if !ok || out.String() != "CHANGED\tbacked up\n" {
		t.Errorf("stdout %v", s.Stdout)
	}
	if said(s) != "" {
		t.Errorf("terminal %q", said(s))
	}
}

func TestRunFailure(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n"}, execx.Result{ExitCode: 78})
	var exitErr *execx.ExitError
	if err := newSudo(f, true).Run(context.Background(), rootInstaller); !errors.As(err, &exitErr) || exitErr.Code != 78 {
		t.Fatalf("got %v", err)
	}
}

func TestNewWiresRealStreams(t *testing.T) {
	if s := New(&execx.Fake{}, term.New()); s.Stdin != os.Stdin || s.Stdout != os.Stdout || s.Runner == nil {
		t.Fatal("New leaves a field unset")
	}
}

// sudo prompts on /dev/tty whatever stdin and stderr are, so a redirected stderr or a piped
// stdin must not stop Ready asking while a controlling terminal exists.
func TestReadyAsksWhenStdinAndStderrAreNotTerminalsButDevTTYOpens(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-v"}, execx.Result{})
	s := newSudo(f, true)
	s.Term.IsTerminal = func(any) bool { return false }
	if err := s.Ready(context.Background(), "Freezing."); err != nil {
		t.Fatalf("got %v", err)
	}
	if !f.Called("sudo -v") {
		t.Error("sudo -v was not run although /dev/tty opens")
	}
}

func TestReadyWithNilOpenTTYCannotPrompt(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
	s := newSudo(f, true)
	s.OpenTTY = nil
	if err := s.Ready(context.Background(), "x"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("got %v", err)
	}
}

// Security audit H1: ccy-teams runs on the terminal a launcher then starts an agent's session
// on, so a credential Ready may have left is dropped before it ends.
func TestForgetWithoutReadyRunsNothing(t *testing.T) {
	f := &execx.Fake{}
	s := newSudo(f, true)
	if err := s.Forget(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls()) != 0 {
		t.Errorf("calls %v", f.Calls())
	}
}

func TestForgetAfterReadyDropsTheCredentialOnce(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{})
	f.On([]string{"sudo", "-k"}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Why."); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Forget(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	calls := f.Calls()
	if len(calls) != 2 || calls[1].Line() != "sudo -k" {
		t.Errorf("calls %v", calls)
	}
}

func TestForgetAfterARefusedReadyStillDrops(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-v"}, execx.Result{ExitCode: 1})
	f.On([]string{"sudo", "-k"}, execx.Result{})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Why."); err == nil {
		t.Fatal("Ready succeeded")
	}
	if err := s.Forget(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !f.Called("sudo -k") {
		t.Errorf("calls %v", f.Calls())
	}
}

func TestForgetThatFailsIsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"sudo", "-n", "-v"}, execx.Result{})
	f.On([]string{"sudo", "-k"}, execx.Result{ExitCode: 1})
	s := newSudo(f, true)
	if err := s.Ready(context.Background(), "Why."); err != nil {
		t.Fatal(err)
	}
	if err := s.Forget(context.Background()); err == nil {
		t.Fatal("a failed sudo -k was not reported")
	}
}

func TestCheckPasswordFeedsItOnStdinIgnoringTheCache(t *testing.T) {
	f := &execx.Fake{}
	fed := false
	f.OnFunc([]string{"sudo", "-k", "-S", "-p", "", "-v"}, func(c execx.Cmd) (execx.Result, error) {
		fed = c.Feed != nil && c.Feed.Secret.Is("right") && c.Feed.After == "\n" && c.Feed.Before == ""
		if !fed {
			return execx.Result{ExitCode: 1, Stderr: []byte("Sorry, try again.\n")}, nil
		}
		return execx.Result{}, nil
	})
	s := newSudo(f, true)
	right, err := execx.NewSecret("SUDO_PASSWORD", "right")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CheckPassword(context.Background(), right); err != nil || !fed {
		t.Fatalf("a right password: %v (fed %v)", err, fed)
	}
	wrong, err := execx.NewSecret("SUDO_PASSWORD", "wrong")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckPassword(context.Background(), wrong); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong password: %v", err)
	}
	f.OnError([]string{"sudo", "-k"}, errors.New("no sudo"))
	if err := s.CheckPassword(context.Background(), right); err == nil || errors.Is(err, ErrWrongPassword) {
		t.Fatalf("sudo not starting: %v", err)
	}
}
