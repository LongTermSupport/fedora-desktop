// Package sudo gets and uses root for the few commands a tool needs it for. Ready
// obtains sudo's credential once, with a reason; AsRoot and Run then use "sudo -n" only, so
// an expired credential fails loudly instead of prompting with no explanation.
package sudo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const cmd = "sudo"

var (
	// ErrNotReady is sudo not being given: no terminal to ask on, or the password was
	// refused or cancelled. The reason has already been printed.
	ErrNotReady = errors.New("sudo is not ready")
	// ErrNeedsPassword is "sudo -n" wanting a password first; nothing was printed.
	ErrNeedsPassword = errors.New("sudo wants a password first")
	// ErrWrongPassword is a password sudo did not accept; nothing was printed.
	ErrWrongPassword = errors.New("sudo did not accept the password")
)

// CheckPassword asks sudo whether pw is this user's password: "sudo -k -S -v", the cached
// credential ignored, the password fed on stdin (never in argv), no prompt printed. With -k that
// run updates no cached credential (sudo's manual), so a right password is fed to a second
// "sudo -S -v", which caches it as Ready does; a wrong one runs nothing more and leaves any
// credential already cached as it was. ErrWrongPassword is sudo refusing the password, told by
// sudo's own words for it: its manual gives the exit status 1 to a refused password and to a
// configuration, permission or syntax error alike (EXIT VALUE), so the status alone cannot say.
// Any other error is sudo not running, another refusal, or not caching a password it accepted.
func (s *Sudo) CheckPassword(ctx context.Context, pw execx.Secret) error {
	if err := s.feedPassword(ctx, pw, "-k", "-S", "-p", "", "-v"); err != nil {
		if exitErr, ok := errors.AsType[*execx.ExitError](err); ok && exitErr.Signal == 0 && refusedPassword(exitErr.Stderr) {
			return fmt.Errorf("%w (%w)", ErrWrongPassword, exitErr)
		}
		return fmt.Errorf("sudo -v: %w", err)
	}
	if err := s.feedPassword(ctx, pw, "-S", "-p", "", "-v"); err != nil {
		return fmt.Errorf("sudo -v, caching the password it accepted: %w", err)
	}
	return nil
}

// refusedPassword is whether sudo's stderr is its refusal of a password: the retry line it prints
// after a wrong one, or the count of incorrect attempts. They are English only under LC_ALL=C,
// which feedPassword sets.
func refusedPassword(stderr string) bool {
	return strings.Contains(stderr, "Sorry, try again.") || strings.Contains(stderr, "incorrect password attempt")
}

// feedPassword runs sudo with args, pw fed on its stdin, its words in English so
// refusedPassword can read them. Cmd.Env is added to the parent's environment (CleanEnv would
// replace it), so PATH and the rest stay.
func (s *Sudo) feedPassword(ctx context.Context, pw execx.Secret, args ...string) error {
	_, err := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: args, Env: []string{"LC_ALL=C"}, Feed: &execx.Feed{Secret: pw, After: "\n"}})
	return err
}

// NeedsPassword is whether sudo would ask for a password now, whatever is cached: "sudo -k -n
// true", which ignores the cached credential and updates none, so asking it changes nothing and
// prints nothing. False is a command that ran without one. True is sudo's own line "sudo: a
// password is required", as AsRoot judges it; any other outcome (another refusal, another exit
// code, sudo not running) is the error, never an answer. The answer is for the command "true": a
// sudoers rule may ask for a password for one command and not for another. The line is sudo's
// English text, so under another language setting the answer is an error, never a wrong one.
func (s *Sudo) NeedsPassword(ctx context.Context) (bool, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: []string{"-k", "-n", "true"}})
	if err == nil {
		return false, nil
	}
	exitErr, ok := errors.AsType[*execx.ExitError](err)
	if ok && exitErr.Code == 1 && asksForPassword(string(res.Stderr)) {
		return true, nil
	}
	return false, fmt.Errorf("sudo -k -n true: %w", err)
}

// Sudo runs commands as root. Stdin is where a password would be typed; Term.Err is where
// it is asked for. Stdout is where Run streams a root command's own output: that output is
// the command's result for the caller, so it is not mixed into the terminal lines.
type Sudo struct {
	Runner execx.Runner
	Term   *term.Term
	Stdin  io.Reader
	Stdout io.Writer
	// OpenTTY opens the controlling terminal. sudo asks for its password there whatever
	// stdin and stderr are, so whether it opens is whether asking is possible. Nil means
	// no terminal to ask on.
	OpenTTY func() (io.ReadCloser, error)
	// asked is whether Ready has run since the last Forget, so a credential may be cached.
	asked bool
}

// New is a Sudo on the process's stdin and stdout, asking on /dev/tty.
func New(r execx.Runner, t *term.Term) *Sudo {
	return &Sudo{Runner: r, Term: t, Stdin: os.Stdin, Stdout: os.Stdout, OpenTTY: openDevTTY}
}

func openDevTTY() (io.ReadCloser, error) {
	return ttyFrom(os.Open("/dev/tty"))
}

// ttyFrom is the result of opening /dev/tty: the terminal to ask on, or the failure to open it.
func ttyFrom(f *os.File, err error) (io.ReadCloser, error) {
	if err != nil {
		return nil, fmt.Errorf("open /dev/tty: %w", err)
	}
	return f, nil
}

// Ready makes sudo's credential available for the root commands that follow. Passwordless
// or cached sudo asks nothing; otherwise why is said, then sudo asks for the login
// password. Failure returns ErrNotReady after printing the reason, and the caller must not
// carry on as if the root command had run.
func (s *Sudo) Ready(ctx context.Context, why string) error {
	s.asked = true
	probe, err := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: []string{"-n", "-v"}})
	if err == nil {
		return nil
	}
	// "-v" wants authentication unless every sudoers entry is NOPASSWD, so on a host with some
	// NOPASSWD entries it fails while root commands run without a password.
	_, rootErr := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: []string{"-n", "true"}})
	if rootErr == nil {
		return nil
	}
	said := strings.TrimRight(string(probe.Stdout)+string(probe.Stderr), "\n")
	if noTTY := s.noTerminal(); noTTY != nil {
		s.Term.PrintError(why + " That needs sudo, and with no terminal there is nowhere to ask for your password (sudo said: " + said + "). Run sudo -v first.")
		return fmt.Errorf("%w: no terminal: %w (sudo -n -v: %w; sudo -n true: %w)", ErrNotReady, noTTY, err, rootErr)
	}
	s.Term.Printf("\n")
	s.Term.Say(why)
	s.Term.Printf("sudo asks for your login password.\n")
	_, err = s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: []string{"-v"}, Stdin: s.Stdin, Stdout: s.Term.Err, Stderr: s.Term.Err})
	if err != nil {
		s.Term.PrintError("sudo was not given your password (three wrong tries, or cancelled).")
		return fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	return nil
}

// Forget drops sudo's cached credential ("sudo -k", which asks nothing) when Ready has run
// since the last Forget, whether or not it asked for a password. A tool whose terminal may next
// run an agent's session calls it before it ends, so that session cannot run root commands on
// the owner's password. Failure is returned: the credential may still be live.
func (s *Sudo) Forget(ctx context.Context) error {
	if !s.asked {
		return nil
	}
	if _, err := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: []string{"-k"}}); err != nil {
		return fmt.Errorf("sudo -k: %w", err)
	}
	s.asked = false
	return nil
}

// Capture runs a root command through "sudo -n" and hands back both streams unprinted, for a
// caller that must keep the command's stderr (it is the text of a failure, not noise). On a
// non-zero exit the Result still carries the streams and the error is the *execx.ExitError;
// sudo wanting a password is additionally ErrNeedsPassword.
func (s *Sudo) Capture(ctx context.Context, argv ...string) (execx.Result, error) {
	return s.CaptureIn(ctx, nil, argv...)
}

// CaptureIn is Capture with the command's stdin, for a command that must not inherit one
// (a command that takes ownership of every stdio it is handed).
func (s *Sudo) CaptureIn(ctx context.Context, stdin io.Reader, argv ...string) (execx.Result, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: append([]string{"-n"}, argv...), Stdin: stdin})
	if exitErr, isExit := errors.AsType[*execx.ExitError](err); isExit && exitErr.Code == 1 && asksForPassword(string(res.Stderr)) {
		return res, fmt.Errorf("%w: %w", ErrNeedsPassword, err)
	}
	return res, err
}

// AsRoot runs a root command through "sudo -n", never prompting, and returns its stdout.
// ErrNeedsPassword means sudo wanted a password first (exit 1 with sudo's own words on
// stderr), and nothing is printed. Any other failure copies the command's stderr to the
// terminal and returns the error.
func (s *Sudo) AsRoot(ctx context.Context, argv ...string) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: cmd, Args: append([]string{"-n"}, argv...)})
	if err == nil {
		return string(res.Stdout), nil
	}
	var exitErr *execx.ExitError
	if !errors.As(err, &exitErr) {
		return "", err
	}
	if exitErr.Code == 1 && asksForPassword(string(res.Stderr)) {
		return "", ErrNeedsPassword
	}
	if _, werr := s.Term.Err.Write(res.Stderr); werr != nil {
		return "", errors.Join(err, werr)
	}
	return "", err
}

// passwordRequired is the line sudo -n prints when it would have had to prompt. Other sudo
// failures (unknown command, unresolvable host, PAM, not permitted) also exit 1 behind a
// "sudo: " prefix and must not be reported as a missing credential.
const passwordRequired = "sudo: a password is required"

// asksForPassword reports whether stderr carries sudo's own refusal line. Only a whole line
// counts, so a root command that prints similar words behind its own prefix is not mistaken.
func asksForPassword(stderr string) bool {
	return slices.Contains(strings.Split(stderr, "\n"), passwordRequired)
}

// Run runs a root command through "sudo -n", streaming its stdout to Stdout and its stderr
// to the terminal as it happens, for use after Ready. A non-zero exit is the *execx.ExitError,
// returned as the runner gave it (a missing credential is not told apart here: Ready has
// checked it); a sudo that could not start is that error alone.
func (s *Sudo) Run(ctx context.Context, argv ...string) error {
	_, err := s.Runner.Run(ctx, execx.Cmd{
		Name: cmd, Args: append([]string{"-n"}, argv...),
		Stdin: s.Stdin, Stdout: s.Stdout, Stderr: s.Term.Err,
	})
	return err
}

// noTerminal is why sudo cannot ask for a password here, or nil when it can: sudo asks on the
// controlling terminal, so whether /dev/tty opens is the test, whatever stdin and stderr are.
func (s *Sudo) noTerminal() error {
	if s.OpenTTY == nil {
		return errors.New("no terminal seam")
	}
	tty, err := s.OpenTTY()
	if err != nil {
		return err
	}
	return tty.Close()
}
