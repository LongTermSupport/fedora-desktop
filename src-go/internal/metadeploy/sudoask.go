package metadeploy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/ttyecho"
	"github.com/LongTermSupport/lts-agentic-go-kit/ui"
)

// SudoAsker is the batch's one sudo password question (issue #707). NeedsPassword says whether
// this host's sudo needs one at all; Ask gets it, checked, as a Secret that only a feed can
// hand on. A run asks at most once, before any unit runs.
type SudoAsker interface {
	NeedsPassword(ctx context.Context) (bool, error)
	Ask(ctx context.Context) (execx.Secret, error)
}

// Terminal is the controlling terminal the question is asked on: read and written directly, with
// the echo turned off for the answer.
type Terminal interface {
	io.ReadWriteCloser
	EchoOff() (restore func() error, err error)
}

// TTYAsker asks on the controlling terminal, never on stdin, an environment variable or a file,
// so no agent can supply the answer and none can read it.
type TTYAsker struct {
	Runner execx.Runner
	// Open opens the controlling terminal; a failure is no terminal to ask on.
	Open func() (Terminal, error)
	// IsTTY tells the Lines prompt the terminal is a person's (term.FileIsTerminal when nil).
	IsTTY func(any) bool
}

// NewTTYAsker asks on /dev/tty through r.
func NewTTYAsker(r execx.Runner) *TTYAsker {
	return &TTYAsker{Runner: r, Open: openDevTTY}
}

// answerLabel is how the value is named wherever it is printed: its name only, never its bytes.
const answerLabel = "META_DEPLOY_SUDO"

// NeedsPassword is sudo -k -n true: -k with a command ignores a cached credential for that run
// (and leaves the cache as it was), so only passwordless sudo passes, as run.bash's runner judges.
func (a *TTYAsker) NeedsPassword(ctx context.Context) (bool, error) {
	_, err := a.Runner.Run(ctx, execx.Cmd{Name: "sudo", Args: []string{"-k", "-n", "true"}})
	var refused *execx.ExitError
	if errors.As(err, &refused) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("sudo -k -n true: %w", err)
	}
	return false, nil
}

// Ask reads the password on the terminal with the echo off and has sudo check it from a feed,
// asking again within the prompt's bound when sudo refuses it.
func (a *TTYAsker) Ask(ctx context.Context) (execx.Secret, error) {
	tty, err := a.Open()
	if err != nil {
		return execx.Secret{}, fmt.Errorf("this host's sudo needs a password and there is no terminal to ask the sudo password on (%w): run CLAUDE/Plan/meta-deploy.bash from a terminal", err)
	}
	lines := &ui.Lines{In: tty, Out: tty, Err: tty, EchoOff: tty.EchoOff, Prog: "meta-deploy", IsTerminal: a.IsTTY}
	check := &sudo.Sudo{Runner: a.Runner}
	var got execx.Secret
	var broken error
	_, askErr := lines.Secret(ctx, ui.Heading{
		Crumbs:  []string{"meta-deploy", "sudo"},
		Context: "Asked once for the whole run: each playbook entry gets it on a pipe, never in a file.",
	}, "Your sudo password", func(reply string) error {
		secret, err := execx.NewSecret(answerLabel, reply)
		if err != nil {
			return err
		}
		complaint, failed := judge(check.CheckPassword(ctx, secret))
		if complaint != nil {
			return complaint
		}
		// A sudo that could not run ends the question: the answer is taken and the run stops on
		// the failure, never asked again.
		broken = failed
		got = secret
		return nil
	})
	err = errors.Join(askErr, broken, lines.Close(), tty.Close())
	if err != nil {
		return execx.Secret{}, fmt.Errorf("the sudo password: %w", err)
	}
	return got, nil
}

// judge splits sudo's answer to a password: a refusal is a complaint the prompt shows before
// asking again; any other failure is the run's, returned apart.
func judge(checked error) (complaint, failed error) {
	if errors.Is(checked, sudo.ErrWrongPassword) {
		return errors.New("sudo did not accept that password"), nil
	}
	return nil, checked
}

// devTTY is /dev/tty opened for reading and writing.
type devTTY struct{ *os.File }

func (t devTTY) EchoOff() (func() error, error) { return ttyecho.Off(int(t.Fd()))() }

func openDevTTY() (Terminal, error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return devTTY{f}, nil
}
