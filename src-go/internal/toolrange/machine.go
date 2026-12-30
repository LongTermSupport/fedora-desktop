package toolrange

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
)

// ErrProbe is an installed tool that is not the release it should be.
var ErrProbe = errors.New("not the release that was installed")

const (
	// playLockModule is the lock every play run on a host takes, asked as run.bash asks it.
	playLockModule = "helpers.play_lock.lock"
	// playLockFD hands the held lock to run.bash: the child's descriptor 3.
	playLockFD = "FEDORA_DESKTOP_PLAY_LOCK_FD=3"
)

// installPending tells the plays to read a tool's pending entry (helpers/tool_release). A play run
// by anything else installs only what was confirmed.
const installPending = "TOOL_VERSIONS_PENDING=1"

// Machine is the real Host: the plays of a checkout, run by run.bash inside a held play lock.
type Machine struct {
	Runner execx.Runner
	Sudo   *sudo.Sudo
	Root   string // the checkout
	Arch   string // as release files are named: amd64, arm64
	Files  string // what the installed files are under; "" is the real root
	Home   string // the home of the user the plays install for
	Stdin  io.Reader
	Out    io.Writer // what the plays print
	held   *os.File
	ready  bool
}

// owned is how one tool is put on: the play that owns it, and every program of the release that play
// installs.
type owned struct {
	play     string
	programs []program
}

// program is one installed file: its path, relative when it is under the home of the play's user, and
// the release's name for it without the architecture.
type program struct{ path, asset string }

func toolOf(tool string) (owned, error) {
	switch tool {
	case "ccy":
		return owned{"playbooks/imports/play-claude-yolo.yml", []program{
			{"/var/local/claude-yolo/claude-yolo", "claude-yolo"},
			{"/var/local/claude-code/cc-claude", "cc-claude"},
			{"/var/local/claude-code/cc-project-dir", "cc-project-dir"},
			{"/var/local/claude-code/cc-token", "cc-token"},
			{".local/bin/ccy-sessions", "ccy-sessions"},
			{".local/bin/ccy-teams", "ccy-teams"},
			{".local/bin/_ccy-network-policy", "ccy-network-policy"},
			{".local/bin/_ccy-session-screen-watch", "ccy-session-screen-watch"},
			{".local/bin/_ccy-session-token-failover", "ccy-session-token-failover"},
			{".local/bin/_ccy-session-usage-snapshot", "ccy-session-usage-snapshot"},
			{".local/bin/_ccy-ssh-alias", "ccy-ssh-alias"},
			{".local/bin/_ccy-token-usable", "ccy-token-usable"},
		}}, nil
	case "teamchat":
		return owned{"playbooks/imports/play-teamchat.yml", []program{
			{"/usr/local/sbin/teamchat-admin", "teamchat-admin"},
			{"/usr/local/bin/teamchat", "teamchat"},
		}}, nil
	default:
		return owned{}, fmt.Errorf("%w: no play here installs %q", ErrRow, tool)
	}
}

// TakePlayLock takes the lock every play run on this host shares, waiting for another run, and
// returns its release. A play Install runs meanwhile runs inside it.
func (m *Machine) TakePlayLock(ctx context.Context) (func() error, error) {
	self, err := user.Current()
	if err != nil {
		return nil, err
	}
	res, err := m.Runner.Run(ctx, execx.Cmd{
		Name: "python3", Args: []string{"-m", playLockModule, "path", "--user", self.Username}, Dir: m.Root, Stderr: m.Out,
	})
	if err != nil {
		return nil, fmt.Errorf("the play lock cannot be used: %w", err)
	}
	// The helper made the file; a link put in its place since is not followed.
	f, err := os.OpenFile(strings.TrimSpace(string(res.Stdout)), os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("the play lock cannot be used: %w", err)
	}
	// flock belongs to the open file, so what the child takes on it is held here.
	if _, err := m.Runner.Run(ctx, execx.Cmd{
		Name: "python3", Args: []string{"-m", playLockModule, "wait", "--fd", "3", "--user", self.Username},
		Dir: m.Root, Stdout: m.Out, Stderr: m.Out, ExtraFiles: []*os.File{f},
	}); err != nil {
		return nil, errors.Join(fmt.Errorf("the play lock was not taken: %w", err), f.Close())
	}
	if err := note(f); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	m.held = f
	return func() error {
		m.held = nil
		return f.Close()
	}, nil
}

// note names this run in the held lock, for the message a run that waits for it prints.
func note(f *os.File) error {
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err := fmt.Fprintf(f, "pid=%d what=tool-versions since=%s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
	return err
}

// WriteLock implements Host. The file is written beside its place and moved onto it. Root reads
// it from stdin: a draft on disk could be changed by any process of this user first.
func (m *Machine) WriteLock(ctx context.Context, path string, l Lock) error {
	text, err := l.Text()
	if err != nil {
		return err
	}
	if !m.ready {
		if err := m.Sudo.Ready(ctx, "The tool lock "+path+" is root's."); err != nil {
			return err
		}
		m.ready = true
	}
	next := path + ".new"
	if res, err := m.Sudo.CaptureIn(ctx, bytes.NewReader(text),
		"install", "-D", "-o", "root", "-g", "root", "-m", "0644", "/dev/stdin", next); err != nil {
		return fmt.Errorf("%s: %w: %s", next, err, bytes.TrimSpace(res.Stderr))
	}
	if _, err := m.Sudo.AsRoot(ctx, "mv", "-T", next, path); err != nil {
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
		play := execx.Cmd{
			Name: "./run.bash", Args: []string{t.play}, Dir: m.Root,
			Env: []string{"RUN_BASH_OFFER_ISSUE=0", installPending}, Unset: []string{"GOFLAGS", "GOTOOLCHAIN"},
			Stdin: m.Stdin, Stdout: m.Out, Stderr: m.Out,
		}
		if m.held != nil {
			play.Env, play.ExtraFiles = append(play.Env, playLockFD), []*os.File{m.held}
		}
		if _, err := m.Runner.Run(ctx, play); err != nil {
			return fmt.Errorf("%s: %w", t.play, err)
		}
	}
	return nil
}

// Probe implements Host: each installed program is the file the release's sums list, and the
// tool runs. ccy's front prints its launcher's version, not the release's, so only teamchat's is
// compared.
func (m *Machine) Probe(ctx context.Context, tool string, e Entry) error {
	t, err := toolOf(tool)
	if err != nil {
		return err
	}
	var absent, partly, wrong []error
	for _, p := range t.programs {
		err := m.isAsset(p.path, p.asset+"-linux-"+m.Arch, e)
		if fsx.Absent(err) {
			absent = append(absent, err)
			partly = append(partly, fmt.Errorf("%w: only part of it is here: no %s", ErrProbe, p.path))
		} else if err != nil {
			wrong = append(wrong, err)
		}
	}
	if len(absent) == len(t.programs) {
		return errors.Join(absent...) // the tool is not here
	}
	if wrong = append(wrong, partly...); len(wrong) > 0 {
		return errors.Join(wrong...)
	}
	if tool == "ccy" {
		_, err := m.version(ctx, execx.Cmd{Name: "/var/local/claude-yolo/claude-yolo", Args: []string{"--version"}})
		return err
	}
	out, err := m.version(ctx, execx.Cmd{Name: "/usr/local/bin/teamchat", Args: []string{"--version"}})
	if err != nil {
		return err
	}
	if said := strings.Fields(out); len(said) == 0 || said[0] != "v"+e.Version.String() {
		return fmt.Errorf("%w: teamchat --version says %q", ErrProbe, strings.TrimSpace(out))
	}
	return nil
}

// version runs cmd, an installed program's --version. One that is here and does not start is never the
// absent tool Probe's caller asks about, so the kind of that error is not passed on.
func (m *Machine) version(ctx context.Context, cmd execx.Cmd) (string, error) {
	res, err := m.Runner.Run(ctx, cmd)
	if fsx.Absent(err) || execx.IsNotInstalled(err) {
		return "", fmt.Errorf("%w: %s is here and does not start: %s", ErrProbe, cmd.Name, err.Error())
	}
	return string(res.Stdout), err
}

func (m *Machine) isAsset(path, asset string, e Entry) error {
	want, ok := e.Sums[asset]
	if !ok {
		return fmt.Errorf("%w: the release lists no %s", ErrProbe, asset)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(m.Home, path)
	}
	got, err := sumOf(filepath.Join(m.Files, path))
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%w: %s is not the release's %s", ErrProbe, path, asset)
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
