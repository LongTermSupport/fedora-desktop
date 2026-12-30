package toolrange_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

const (
	ccyFront      = "/var/local/claude-yolo/claude-yolo"
	teamchatAdmin = "/usr/local/sbin/teamchat-admin"
	teamchatFront = "/usr/local/bin/teamchat"
)

// rig is a Machine over a scratch root and fake programs. sudo's install and mv really happen.
type rig struct {
	t    *testing.T
	fake *execx.Fake
	err  bytes.Buffer
	m    *toolrange.Machine
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, fake: &execx.Fake{}}
	for _, p := range [][]string{{"sudo"}, {"./run.bash"}, {ccyFront}} {
		r.fake.On(p, execx.Result{})
	}
	r.fake.OnFunc([]string{"sudo", "-n", "install"}, func(c execx.Cmd) (execx.Result, error) {
		from, to := c.Args[len(c.Args)-2], c.Args[len(c.Args)-1]
		if from != "/dev/stdin" {
			t.Errorf("root reads the lock from %s, which its writer's user can change", from)
		}
		data, err := io.ReadAll(c.Stdin)
		if err != nil {
			return execx.Result{}, err
		}
		return execx.Result{}, errors.Join(os.MkdirAll(filepath.Dir(to), 0o755), os.WriteFile(to, data, 0o600))
	})
	r.fake.OnFunc([]string{"sudo", "-n", "mv"}, func(c execx.Cmd) (execx.Result, error) {
		return execx.Result{}, os.Rename(c.Args[len(c.Args)-2], c.Args[len(c.Args)-1])
	})
	tm := &term.Term{Err: &r.err, IsTerminal: func(any) bool { return false }, Getenv: func(string) string { return "" }}
	r.m = &toolrange.Machine{
		Runner: r.fake, Sudo: &sudo.Sudo{Runner: r.fake, Term: tm, Stdout: &r.err},
		Root: "/checkout", Arch: "amd64", Files: t.TempDir(), Home: "/home/<user>", Out: &r.err,
	}
	return r
}

// put places a program and returns an entry whose sums list it as asset.
func (r *rig) put(path, asset, version string) toolrange.Entry {
	r.t.Helper()
	at := filepath.Join(r.m.Files, path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(path), 0o600)); err != nil {
		r.t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(path))
	e := entry(r.t, version)
	e.Sums = map[string]string{asset: hex.EncodeToString(sum[:])}
	return e
}

func (r *rig) ran(prefix string) []execx.Cmd {
	var out []execx.Cmd
	for _, c := range r.fake.Calls() {
		if strings.HasPrefix(c.Line(), prefix) {
			out = append(out, c)
		}
	}
	return out
}

// The lock file is root's, and is never seen half written.
func TestTheLockIsPutInPlaceByRootInOneStep(t *testing.T) {
	r := newRig(t)
	path := filepath.Join(t.TempDir(), "new", "lock.json")
	e := entry(t, "0.1.5")
	want := toolrange.Lock{"ccy": {Confirmed: &e}}
	if err := r.m.WriteLock(context.Background(), path, want); err != nil {
		t.Fatal(err)
	}
	got, err := toolrange.ReadLock(path)
	if err != nil || got["ccy"].Confirmed == nil || got["ccy"].Confirmed.Version != e.Version {
		t.Fatalf("%+v %v", got, err)
	}
	made := r.ran("sudo -n install")
	if len(made) != 1 || !strings.Contains(made[0].Line(), "-o root -g root -m 0644") || made[0].Args[len(made[0].Args)-1] == path {
		t.Errorf("%+v", made)
	}
	if err := r.m.WriteLock(context.Background(), path, want); err != nil {
		t.Fatal(err)
	}
	if asked := r.ran("sudo -n -v"); len(asked) != 1 {
		t.Errorf("sudo was made ready %d times", len(asked))
	}
}

func TestALockThatCannotBeWrittenIsAnError(t *testing.T) {
	for _, step := range []string{"-v", "install", "mv"} {
		r := newRig(t)
		r.fake.On([]string{"sudo", "-n", step}, execx.Result{ExitCode: 1})
		r.fake.On([]string{"sudo", "-n", "true"}, execx.Result{ExitCode: 1})
		path := filepath.Join(t.TempDir(), "lock.json")
		if err := r.m.WriteLock(context.Background(), path, toolrange.Lock{}); err == nil {
			t.Errorf("%s: no error", step)
		}
		if got, err := os.Stat(path); err == nil {
			t.Errorf("%s: %s is there", step, got.Name())
		}
	}
}

func TestEachToolIsPutOnByItsOwnPlay(t *testing.T) {
	ccy, teamchat := toolrange.Step{Tool: "ccy"}, toolrange.Step{Tool: "teamchat"}
	const claudeYolo, bus = "playbooks/imports/play-claude-yolo.yml", "playbooks/imports/play-teamchat.yml"
	for _, tc := range []struct {
		steps []toolrange.Step
		play  string
	}{
		{[]toolrange.Step{ccy}, claudeYolo},
		{[]toolrange.Step{teamchat}, bus},
		{[]toolrange.Step{ccy, teamchat}, claudeYolo}, // that play installs both
	} {
		r := newRig(t)
		if err := r.m.Install(context.Background(), tc.steps); err != nil {
			t.Fatal(err)
		}
		got := r.ran("./run.bash")
		if len(got) != 1 || !slices.Equal(got[0].Args, []string{tc.play}) || got[0].Dir != "/checkout" {
			t.Fatalf("%+v", got)
		}
		for _, name := range []string{"GOFLAGS", "GOTOOLCHAIN"} { // the wrapper's, for building this command
			if !slices.Contains(got[0].Unset, name) {
				t.Errorf("the play still gets %s", name)
			}
		}
	}
}

func TestAPlayThatFailsOrIsNotKnownIsAnError(t *testing.T) {
	r := newRig(t)
	r.fake.On([]string{"./run.bash"}, execx.Result{ExitCode: 2})
	if err := r.m.Install(context.Background(), []toolrange.Step{{Tool: "ccy"}}); !execx.ExitedNonZero(err) {
		t.Errorf("%v", err)
	}
	if err := r.m.Install(context.Background(), []toolrange.Step{{Tool: "gone"}}); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("%v", err)
	}
	if err := r.m.Probe(context.Background(), "gone", entry(t, "0.1.5")); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("%v", err)
	}
}

func TestTheProbeOfCcy(t *testing.T) {
	r := newRig(t)
	good := r.putCcy()
	if err := r.m.Probe(context.Background(), "ccy", good); err != nil {
		t.Fatal(err)
	}
	r.fake.On([]string{ccyFront, "--version"}, execx.Result{ExitCode: 1})
	if err := r.m.Probe(context.Background(), "ccy", good); !execx.ExitedNonZero(err) {
		t.Errorf("a front that does not run: %v", err)
	}
}

func TestTheProbeOfTeamchat(t *testing.T) {
	for says, ok := range map[string]bool{
		"v0.1.72 0123abcd\n":  true,
		"v0.1.720 0123abcd\n": false,
		"v0.1.7 0123abcd\n":   false,
		"":                    false,
	} {
		r := newRig(t)
		e := r.putTeamchat()
		r.fake.On([]string{teamchatFront, "--version"}, execx.Result{Stdout: []byte(says)})
		if err := r.m.Probe(context.Background(), "teamchat", e); (err == nil) != ok {
			t.Errorf("%q: %v", says, err)
		}
	}
}

// A program that is here and does not start is a broken install. Its own error can be the one a
// missing file gives (its interpreter is gone), and the host is not without the tool for that.
func TestAProgramThatDoesNotStartIsNotAnAbsentTool(t *testing.T) {
	for tool, front := range map[string]string{"ccy": ccyFront, "teamchat": teamchatFront} {
		r := newRig(t)
		e := map[string]func() toolrange.Entry{"ccy": r.putCcy, "teamchat": r.putTeamchat}[tool]()
		r.fake.OnError([]string{front, "--version"}, &fs.PathError{Op: "fork/exec", Path: front, Err: syscall.ENOENT})
		err := r.m.Probe(context.Background(), tool, e)
		if !errors.Is(err, toolrange.ErrProbe) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %v", tool, err)
		}
	}
}

func (r *rig) putTeamchat() toolrange.Entry {
	r.t.Helper()
	e := r.put(teamchatAdmin, "teamchat-admin-linux-amd64", "0.1.72")
	maps.Copy(e.Sums, r.put(teamchatFront, "teamchat-linux-amd64", "0.1.72").Sums)
	return e
}

func TestBothTeamchatProgramsAreTheRelease(t *testing.T) {
	for _, path := range []string{teamchatAdmin, teamchatFront} {
		r := newRig(t)
		e := r.putTeamchat()
		r.fake.On([]string{teamchatFront, "--version"}, execx.Result{Stdout: []byte("v0.1.72 0123abcd\n")})
		if err := os.WriteFile(filepath.Join(r.m.Files, path), []byte("else"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := r.m.Probe(context.Background(), "teamchat", e); !errors.Is(err, toolrange.ErrProbe) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// The plays run inside the lock this command holds, and outside it once it is let go.
func TestThePlaysRunInsideTheHeldPlayLock(t *testing.T) {
	r := newRig(t)
	path := filepath.Join(t.TempDir(), "plays.lock")
	if err := os.WriteFile(path, []byte("pid=1 what=an-older-and-much-longer-holder since=then\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fake.On([]string{"python3", "-m", "helpers.play_lock.lock", "path"}, execx.Result{Stdout: []byte(path + "\n")})
	r.fake.On([]string{"python3", "-m", "helpers.play_lock.lock", "wait", "--fd", "3"}, execx.Result{})
	release, err := r.m.TakePlayLock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if note, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(note), "pid=") || strings.Count(string(note), "\n") != 1 || !strings.Contains(string(note), "what=tool-versions ") {
		t.Errorf("%q %v", note, err)
	}
	steps := []toolrange.Step{{Tool: "ccy"}}
	if err := errors.Join(r.m.Install(context.Background(), steps), release(), r.m.Install(context.Background(), steps)); err != nil {
		t.Fatal(err)
	}
	const handed = "FEDORA_DESKTOP_PLAY_LOCK_FD=3"
	runs := r.ran("./run.bash")
	if len(runs) != 2 || len(runs[0].ExtraFiles) != 1 || !slices.Contains(runs[0].Env, handed) || !slices.Contains(runs[0].Env, "TOOL_VERSIONS_PENDING=1") {
		t.Fatalf("%+v", runs)
	}
	if len(runs[1].ExtraFiles) != 0 || slices.Contains(runs[1].Env, handed) {
		t.Errorf("a released lock was handed on: %+v", runs[1])
	}
}

func TestAPlayLockThatCannotBeTakenIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plays.lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ path, wait execx.Result }{
		"no place for it":   {path: execx.Result{ExitCode: 3}},
		"a link":            {path: execx.Result{Stdout: []byte(link + "\n")}},
		"another run's yet": {path: execx.Result{Stdout: []byte(path + "\n")}, wait: execx.Result{ExitCode: 75}},
	} {
		r := newRig(t)
		r.fake.On([]string{"python3", "-m", "helpers.play_lock.lock", "path"}, tc.path)
		r.fake.On([]string{"python3", "-m", "helpers.play_lock.lock", "wait"}, tc.wait)
		if release, err := r.m.TakePlayLock(context.Background()); err == nil || release != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAProgramThatIsNotTheLockedFileFailsItsProbe(t *testing.T) {
	for name, change := range map[string]func(*rig, *toolrange.Entry){
		"other bytes": func(r *rig, _ *toolrange.Entry) {
			if err := os.WriteFile(filepath.Join(r.m.Files, ccyFront), []byte("else"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"not there": func(r *rig, _ *toolrange.Entry) {
			if err := os.Remove(filepath.Join(r.m.Files, ccyFront)); err != nil {
				t.Fatal(err)
			}
		},
		"not built for this machine": func(r *rig, _ *toolrange.Entry) { r.m.Arch = "arm64" },
	} {
		r := newRig(t)
		e := r.putCcy()
		change(r, &e)
		if err := r.m.Probe(context.Background(), "ccy", e); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
