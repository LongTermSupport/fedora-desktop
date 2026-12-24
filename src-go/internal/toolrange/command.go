package toolrange

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/incontainer"
)

const (
	// RootEnv names the checkout; scripts/tool-versions.bash sets it.
	RootEnv = "TOOL_VERSIONS_ROOT"
	// RangeFile is the range file in the checkout.
	RangeFile = "vars/tool-ranges.yml"
	// lockPath is the lock file on the host.
	lockPath = "/var/local/fedora-desktop/tool-lock.json"
)

// Env is what the command takes from its process.
type Env struct {
	Getenv      func(string) string
	InContainer func() bool
	LockPath    string
	Files       string // what the installed programs are under; "" is the real root
	Stdin       io.Reader
	Out, Err    io.Writer
}

// NewEnv is the real one.
func NewEnv() Env {
	return Env{Getenv: os.Getenv, InContainer: incontainer.Here, LockPath: lockPath, Stdin: os.Stdin, Out: os.Stdout, Err: os.Stderr}
}

// Run is the whole command.
func (e Env) Run(ctx context.Context, args []string) term.ExitCode {
	app := App{Out: e.Out, Err: e.Err}
	if !term.AsksHelp(args) {
		if err := e.fill(&app); err != nil {
			var p term.Printer
			p.Print(e.Err, "tool-versions: "+err.Error()+"\n")
			return term.ExitFailure
		}
	}
	return app.Run(ctx, args)
}

func (e Env) fill(app *App) error {
	root := e.Getenv(RootEnv)
	switch {
	case e.InContainer():
		return errors.New("this changes what a host has installed: run it on the host, not in a container")
	case root == "":
		return errors.New(RootEnv + " is not set: run scripts/tool-versions.bash")
	}
	data, err := os.ReadFile(filepath.Join(root, RangeFile))
	if fsx.Absent(err) {
		return errors.New("tool ranges are not in use: this checkout has no " + RangeFile)
	}
	if err != nil {
		return err
	}
	if app.Rows, err = Parse(data); err != nil {
		return fmt.Errorf("%s: %w", RangeFile, err)
	}
	on, err := SwitchedOn(data)
	if err != nil {
		return fmt.Errorf("%s: %w", RangeFile, err)
	}
	app.Off = !on
	pins, err := ReadPins(root)
	if err != nil {
		return err
	}
	self, err := user.Current()
	if err != nil {
		return err
	}
	runner := execx.OS{}
	tm := term.New()
	tm.Err = e.Err
	m := &Machine{Runner: runner, Sudo: sudo.New(runner, tm), Root: root, Arch: runtime.GOARCH, Files: e.Files, Home: self.HomeDir, Stdin: e.Stdin, Out: e.Err}
	app.Updater = Updater{Resolver: Resolver{Source: NewGitHub(), Verifier: SSHVerifier{Runner: runner}}, Host: m, Path: e.LockPath, Pins: pins}
	app.PlayLock = m.TakePlayLock
	return nil
}
