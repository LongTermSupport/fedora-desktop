package toolrange

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/incontainer"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/playlock"
)

const (
	// RootEnv names the checkout; scripts/tool-versions.bash sets it.
	RootEnv = "TOOL_VERSIONS_ROOT"
	// RangeFile is the range file in the checkout.
	RangeFile = "vars/tool-ranges.yml"
	// lockPath is the lock file on the host.
	lockPath = "/var/local/fedora-desktop/tool-lock.json"
	// lockWait is how long another play run is waited for, as run.bash waits.
	lockWait = 30 * time.Minute
)

// Env is what the command takes from its process.
type Env struct {
	Getenv      func(string) string
	InContainer func() bool
	LockPath    string
	In          io.Reader
	Out, Err    io.Writer
}

// NewEnv is the real one.
func NewEnv() Env {
	return Env{Getenv: os.Getenv, InContainer: incontainer.Here, LockPath: lockPath, In: os.Stdin, Out: os.Stdout, Err: os.Stderr}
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
	runner := execx.OS{}
	tm := term.New()
	tm.Err = e.Err
	m := &Machine{Runner: runner, Sudo: sudo.New(runner, tm), Root: root, Arch: runtime.GOARCH, Stdin: e.In, Out: e.Err}
	app.Updater = Updater{Resolver: Resolver{Source: NewGitHub(), Verifier: SSHVerifier{Runner: runner}}, Host: m, Path: e.LockPath}
	app.PlayLock = func(ctx context.Context) (func() error, error) { return e.playLock(ctx, m) }
	return nil
}

// playLock takes the lock every play run on this host shares, and gives it to m's plays.
func (e Env) playLock(ctx context.Context, m *Machine) (func() error, error) {
	w := playlock.Waiter{
		RuntimeDir: playlock.RuntimeDir(e.Getenv, os.Getuid()), UID: os.Getuid(), GID: os.Getgid(), PID: os.Getpid(),
		Now: time.Now, Sleep: clock.System().Sleep,
	}
	said := false
	var p term.Printer
	held, err := w.Take(ctx, "tool-versions", lockWait, func(h playlock.Holder, _ time.Duration) {
		if !said {
			p.Print(e.Err, "tool-versions: waiting for another play run: "+h.Describe(time.Now())+"\n")
		}
		said = true
	})
	if err != nil {
		return nil, err
	}
	if err := p.Err(); err != nil {
		return nil, errors.Join(err, held.Release())
	}
	m.Held = held
	return held.Release, nil
}
