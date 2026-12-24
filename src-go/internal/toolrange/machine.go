package toolrange

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/playlock"
)

// ErrProbe is an installed tool that is not the release it should be.
var ErrProbe = errors.New("not the release that was installed")

// Machine is the real Host: the plays of a checkout, run by run.bash inside a held play lock.
type Machine struct {
	Runner execx.Runner
	Sudo   *sudo.Sudo
	Root   string // the checkout
	Arch   string // as release files are named: amd64, arm64
	Files  string // what the installed files are under; "" is the real root
	Stdin  io.Reader
	Out    io.Writer // what the plays print
	Held   *playlock.Lock
	ready  bool
}

// owned is how one tool is put on: the play that owns it, and a program of it as its release
// names the file.
type owned struct{ play, file, asset string }

func toolOf(tool string) (owned, error) {
	switch tool {
	case "ccy":
		return owned{"playbooks/imports/play-claude-yolo.yml", "/var/local/claude-yolo/claude-yolo", "claude-yolo"}, nil
	case "teamchat":
		return owned{"playbooks/imports/play-teamchat.yml", "/usr/local/sbin/teamchat-admin", "teamchat-admin"}, nil
	default:
		return owned{}, fmt.Errorf("%w: no play here installs %q", ErrRow, tool)
	}
}

// WriteLock implements Host. The file is written beside its place and moved onto it.
func (m *Machine) WriteLock(ctx context.Context, path string, l Lock) (err error) {
	dir, err := os.MkdirTemp("", "tool-lock-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	draft := filepath.Join(dir, "lock.json")
	if err = l.Write(draft); err != nil {
		return err
	}
	if !m.ready {
		if err = m.Sudo.Ready(ctx, "The tool lock "+path+" is root's."); err != nil {
			return err
		}
		m.ready = true
	}
	next := path + ".new"
	if _, err = m.Sudo.AsRoot(ctx, "install", "-D", "-o", "root", "-g", "root", "-m", "0644", draft, next); err != nil {
		return fmt.Errorf("%s: %w", next, err)
	}
	if _, err = m.Sudo.AsRoot(ctx, "mv", "-T", next, path); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Install implements Host. ccy's play installs the host's teamchat too, so one run does both.
func (m *Machine) Install(ctx context.Context, steps []Step) error {
	withCcy := slices.ContainsFunc(steps, func(s Step) bool { return s.Tool == "ccy" })
	for _, s := range steps {
		t, err := toolOf(s.Tool)
		if err != nil {
			return err
		}
		if s.Tool == "teamchat" && withCcy {
			continue
		}
		files, env := m.Held.Delegate()
		if _, err := m.Runner.Run(ctx, execx.Cmd{
			Name: "./run.bash", Args: []string{t.play}, Dir: m.Root,
			Env: append(env, "RUN_BASH_OFFER_ISSUE=0"), Unset: []string{"GOFLAGS", "GOTOOLCHAIN"},
			ExtraFiles: files, Stdin: m.Stdin, Stdout: m.Out, Stderr: m.Out,
		}); err != nil {
			return fmt.Errorf("%s: %w", t.play, err)
		}
	}
	return nil
}

// Probe implements Host: the installed program is the file the release's sums list, and it runs.
// ccy's front prints its launcher's version, not the release's, so only teamchat's is compared.
func (m *Machine) Probe(ctx context.Context, tool string, e Entry) error {
	t, err := toolOf(tool)
	if err != nil {
		return err
	}
	asset := t.asset + "-linux-" + m.Arch
	want, ok := e.Sums[asset]
	if !ok {
		return fmt.Errorf("%w: the release lists no %s", ErrProbe, asset)
	}
	got, err := sumOf(filepath.Join(m.Files, t.file))
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%w: %s is not the release's %s", ErrProbe, t.file, asset)
	}
	if tool == "ccy" {
		_, err = m.Runner.Run(ctx, execx.Cmd{Name: "/var/local/claude-yolo/claude-yolo", Args: []string{"--version"}})
		return err
	}
	res, err := m.Runner.Run(ctx, execx.Cmd{Name: "/usr/local/bin/teamchat", Args: []string{"--version"}})
	if err != nil {
		return err
	}
	if said := strings.Fields(string(res.Stdout)); len(said) == 0 || said[0] != "v"+e.Version.String() {
		return fmt.Errorf("%w: teamchat --version says %q", ErrProbe, strings.TrimSpace(string(res.Stdout)))
	}
	return nil
}

func sumOf(path string) (sum string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
