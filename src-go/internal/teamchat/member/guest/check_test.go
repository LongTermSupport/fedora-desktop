package guest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix/fakehs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

var errKernel = errors.New("not in this kernel")

type fakeKernel struct {
	pidfd, inotify error
	watched        []string
}

func (k *fakeKernel) Pidfd() error { return k.pidfd }

func (k *fakeKernel) Inotify(dir string) error {
	k.watched = append(k.watched, dir)
	return k.inotify
}

// guestWorld is a guest whose user `agent` has gh, tmux and claude on the unit's PATH, a gh
// logged in, a kernel with pidfd and inotify, and a homeserver that answers.
type guestWorld struct {
	home   string
	system []string
	sys    *fakeSystem
	run    *execx.Fake
	kernel *fakeKernel
	srv    *fakehs.Server
	// attachPath, when set, is the PATH the attach itself runs with.
	attachPath string
	// passwd and shell are the guest's passwd database and the user's login shell, which
	// answers claude at ~/.local/bin/claude.
	passwd, shell string
}

func fixedNow() time.Time { return time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC) }

func newGuestWorld(t *testing.T) *guestWorld {
	t.Helper()
	w := &guestWorld{home: home(t), system: []string{dir(t, "usr-local-bin"), dir(t, "usr-bin"), dir(t, "bin")}}
	w.sys = agentSystem(w.home)
	w.run = &execx.Fake{}
	w.kernel = &fakeKernel{}
	executable(t, filepath.Join(w.system[1], "gh"))
	executable(t, filepath.Join(w.system[1], "tmux"))
	// Claude Code's own installer links ~/.local/bin/claude to a versioned file.
	versioned := filepath.Join(w.home, ".local", "share", "claude", "versions", "1.0.0")
	executable(t, versioned)
	if err := os.MkdirAll(filepath.Join(w.home, ".local", "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(versioned, filepath.Join(w.home, ".local", "bin", "claude")); err != nil {
		t.Fatal(err)
	}
	w.passwd = filepath.Join(t.TempDir(), "passwd")
	w.shell = filepath.Join(t.TempDir(), "bash")
	executable(t, w.shell)
	passwd := "agent:x:1000:1000::" + w.home + ":" + w.shell + "\n"
	if err := os.WriteFile(w.passwd, []byte(passwd), 0o644); err != nil {
		t.Fatal(err)
	}
	w.run.On([]string{w.shell}, execx.Result{Stdout: []byte(shellAnswer(cleanLink(t, filepath.Join(w.home, ".local", "bin", "claude")), ""))})
	w.run.On([]string{filepath.Join(w.system[1], "gh"), "auth", "status"}, execx.Result{Stdout: []byte("Logged in to github.com account someone\n")})
	w.srv = fakehs.New(fakehs.Options{ServerName: "bus.example.com", Now: fixedNow, Quirks: fakehs.TuwunelQuirks()})
	if err := w.srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.srv.Close(); err != nil {
			t.Error(err)
		}
	})
	return w
}

// cleanLink is a link called claude to target, in a directory whose path is of the unit grammar
// (a subtest's temporary directory is named after it, commas and all).
func cleanLink(t *testing.T, target string) string {
	t.Helper()
	d, err := os.MkdirTemp("", "guest-bin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(d); err != nil {
			t.Error(err)
		}
	})
	link := filepath.Join(d, "claude")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func dir(t *testing.T, name string) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

func executable(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (w *guestWorld) checker() Checker {
	return Checker{Sys: w.sys, Run: w.run, Kernel: w.kernel, SystemDirs: w.system, Shell: Shell{Run: w.run, Passwd: w.passwd, SystemDirs: w.system}}
}

func (w *guestWorld) stdin() string {
	return `{"v":2,"team":"alpha","base_url":"` + w.srv.URL() + `","tls_ca":""}`
}

func alpha(t *testing.T) paths.TeamID {
	t.Helper()
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return team
}

func (w *guestWorld) check(t *testing.T, stdin string) error {
	t.Helper()
	return w.checker().Check(t.Context(), agentUser(t), alpha(t), Input{Stdin: strings.NewReader(stdin)})
}

// GU2: every check passes; the login shell is asked for claude (R77), then gh is run once, at
// the path found on the unit's PATH, with that PATH and the home; tmux is only looked at.
func TestCheckPasses(t *testing.T) {
	w := newGuestWorld(t)
	if err := w.check(t, w.stdin()); err != nil {
		t.Fatal(err)
	}
	calls := w.run.Calls()
	if len(calls) != 2 || calls[0].Name != w.shell {
		t.Fatalf("calls %v: only the login shell and gh auth status run", calls)
	}
	gh := calls[1]
	if gh.Name != filepath.Join(w.system[1], "gh") || !slices.Equal(gh.Args, []string{"auth", "status", "--hostname", "github.com"}) {
		t.Errorf("gh ran as %s", gh.Line())
	}
	wantPath := "PATH=" + w.home + "/.local/bin:" + strings.Join(w.system, ":")
	if !slices.Equal(gh.Env, []string{wantPath, "HOME=" + w.home}) {
		t.Errorf("gh env %v, want %s and the home", gh.Env, wantPath)
	}
	if gh.Stdout != nil || gh.Stderr != nil {
		t.Error("gh's output would reach the op's own streams")
	}
	if !slices.Equal(w.kernel.watched, []string{w.home}) {
		t.Errorf("inotify watched %v", w.kernel.watched)
	}
}

func TestUnitPath(t *testing.T) {
	if got := UnitPath("/srv/guest-home", SystemDirs); got != "/srv/guest-home/.local/bin:/usr/local/bin:/usr/bin:/bin" {
		t.Errorf("unit PATH = %s", got)
	}
}

func TestNewChecker(t *testing.T) {
	c := NewChecker()
	if c.Sys != (OS{}) || c.Kernel != (LinuxKernel{}) || !slices.Equal(c.SystemDirs, SystemDirs) || c.Shell.Passwd != NewShell().Passwd {
		t.Errorf("checker = %+v", c)
	}
	if _, ok := c.Run.(execx.OS); !ok {
		t.Errorf("runner %T", c.Run)
	}
}

func TestOpCheckChangesNothing(t *testing.T) {
	changes, ok := ChangesOf("guest check")
	if !ok || len(changes) != 0 || OpCheck.Busy {
		t.Errorf("guest check: %v, %v, busy %v", changes, ok, OpCheck.Busy)
	}
}

func TestCheckRefusesTheCallerFirst(t *testing.T) {
	w := newGuestWorld(t)
	w.sys.uid = 0
	wantCode(t, w.check(t, "not even json"), 78, exits.CodeIdentity)
	if len(w.run.Calls()) != 0 {
		t.Error("gh ran for a refused caller")
	}
}

// The stdin contract (n3-D6): one strict object, its team --team; any miss is 64 usage.
func TestCheckRefusesItsStdin(t *testing.T) {
	cases := map[string]string{
		"not json":      `{"v":2`,
		"not an object": `[1]`,
		"extra key":     `{"v":2,"team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":"","x":1}`,
		"missing key":   `{"v":2,"team":"alpha","base_url":"http://127.0.0.1:1"}`,
		"twin key":      `{"v":2,"team":"alpha","team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":""}`,
		"v 1":           `{"v":1,"team":"alpha","base_url":"http://127.0.0.1:1","plain_http_hosts":[]}`,
		"v 1 with a CA": `{"v":1,"team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":""}`,
		"v 3":           `{"v":3,"team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":""}`,
		"another team":  `{"v":2,"team":"beta","base_url":"http://127.0.0.1:1","tls_ca":""}`,
		"bad team":      `{"v":2,"team":"Alpha!","base_url":"http://127.0.0.1:1","tls_ca":""}`,
		"url a number":  `{"v":2,"team":"alpha","base_url":1,"tls_ca":""}`,
		"ca a list":     `{"v":2,"team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":["x"]}`,
		"ca a number":   `{"v":2,"team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":1}`,
		"the old key":   `{"v":2,"team":"alpha","base_url":"http://127.0.0.1:1","plain_http_hosts":[]}`,
		"oversized":     `{"v":2,"team":"alpha","base_url":"http://127.0.0.1:1","tls_ca":"` + strings.Repeat("1", stdinCap) + `"}`,
	}
	for name, stdin := range cases {
		t.Run(name, func(t *testing.T) {
			w := newGuestWorld(t)
			err := w.check(t, stdin)
			wantCode(t, err, 64, exits.CodeUsage)
			if strings.Contains(err.Error(), "beta") || strings.Contains(err.Error(), "127.0.0.1") {
				t.Errorf("message quotes stdin: %s", err)
			}
		})
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("closed") }

func TestCheckRefusesAnUnreadableStdin(t *testing.T) {
	w := newGuestWorld(t)
	wantCode(t, w.checker().Check(t.Context(), agentUser(t), alpha(t), Input{Stdin: failReader{}}), 64, exits.CodeUsage)
}

func TestCheckRefusesAHomeOfAnother(t *testing.T) {
	w := newGuestWorld(t)
	w.sys.accounts[0].Home = filepath.Join(w.home, "absent")
	wantCode(t, w.check(t, w.stdin()), 78, exits.CodeHome)
}

// GU2: each program is an executable regular file on exactly the unit's PATH.
func TestCheckFindsEachProgram(t *testing.T) {
	cases := map[string]struct {
		change func(w *guestWorld) error
		code   string
	}{
		"no gh": {func(w *guestWorld) error { return os.Remove(filepath.Join(w.system[1], "gh")) }, exits.CodeGh},
		"gh not executable": {func(w *guestWorld) error {
			return os.Chmod(filepath.Join(w.system[1], "gh"), 0o644)
		}, exits.CodeGh},
		"gh a directory": {func(w *guestWorld) error {
			return errors.Join(os.Remove(filepath.Join(w.system[1], "gh")), os.Mkdir(filepath.Join(w.system[1], "gh"), 0o755))
		}, exits.CodeGh},
		"gh only on the attach's PATH": {func(w *guestWorld) error {
			elsewhere := filepath.Join(w.home, "elsewhere")
			w.attachPath = elsewhere
			return errors.Join(os.Mkdir(elsewhere, 0o755), os.Rename(filepath.Join(w.system[1], "gh"), filepath.Join(elsewhere, "gh")))
		}, exits.CodeGh},
		"no tmux":   {func(w *guestWorld) error { return os.Remove(filepath.Join(w.system[1], "tmux")) }, exits.CodeTmux},
		"no claude": {func(w *guestWorld) error { return os.Remove(filepath.Join(w.home, ".local", "bin", "claude")) }, exits.CodeClaude},
		"claude a dangling link": {func(w *guestWorld) error {
			return os.Remove(filepath.Join(w.home, ".local", "share", "claude", "versions", "1.0.0"))
		}, exits.CodeClaude},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newGuestWorld(t)
			if err := c.change(w); err != nil {
				t.Fatal(err)
			}
			if w.attachPath != "" {
				t.Setenv("PATH", w.attachPath)
			}
			wantCode(t, w.check(t, w.stdin()), 78, c.code)
			if w.run.Called(filepath.Join(w.system[1], "gh") + " auth") {
				t.Errorf("ran %v before every program was found", w.run.Calls())
			}
		})
	}
}

// The first executable on the PATH is the one run, as a shell would; a non-executable earlier
// one is passed over.
func TestCheckRunsTheFirstGhOnThePath(t *testing.T) {
	w := newGuestWorld(t)
	early := filepath.Join(w.home, ".local", "bin", "gh")
	if err := os.WriteFile(early, []byte("not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
	executable(t, filepath.Join(w.system[2], "gh"))
	if err := w.check(t, w.stdin()); err != nil {
		t.Fatal(err)
	}
	if calls := w.run.Calls(); len(calls) != 2 || calls[1].Name != filepath.Join(w.system[1], "gh") {
		t.Errorf("ran %v", calls)
	}
}

// gh not logged in is 78 gh, and the message says why gh failed (its exit status, the signal
// that ended it, or why it could not be run) without quoting gh, whose output names the account.
func TestCheckNeedsGhLoggedIn(t *testing.T) {
	gh := func(w *guestWorld) []string { return []string{filepath.Join(w.system[1], "gh")} }
	for name, c := range map[string]struct {
		answer func(execx.Cmd) (execx.Result, error)
		cause  string
	}{
		"refused": {func(execx.Cmd) (execx.Result, error) {
			return execx.Result{ExitCode: 1, Stderr: []byte("You are not logged into any GitHub hosts\n")}, nil
		}, "exited 1"},
		"killed": {func(c execx.Cmd) (execx.Result, error) {
			return execx.Result{}, &execx.ExitError{Name: c.Name, Code: -1, Signal: syscall.SIGKILL, Stderr: "You are not logged into any GitHub hosts"}
		}, "was ended by SIGKILL"},
		"not started": {func(execx.Cmd) (execx.Result, error) {
			return execx.Result{}, errors.New("exec format error")
		}, "could not be run"},
		"not started, the kernel's reason": {func(c execx.Cmd) (execx.Result, error) {
			return execx.Result{}, fmt.Errorf("run gh: %w", &os.PathError{Op: "fork/exec", Path: c.Name, Err: syscall.ENOEXEC})
		}, "could not be run (ENOEXEC)"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newGuestWorld(t)
			w.run.OnFunc(gh(w), c.answer)
			err := w.check(t, w.stdin())
			wantCode(t, err, 78, exits.CodeGh)
			if want := "gh auth status --hostname github.com " + c.cause + " as guest user agent:"; !strings.Contains(err.Error(), want) {
				t.Errorf("message %q, want %q in it", err, want)
			}
			if strings.Contains(err.Error(), "logged into") {
				t.Errorf("message quotes gh: %s", err)
			}
		})
	}
}

// A gh past its bound is said to be one, in the words of ghTimeout; a gh that ended with a
// process of its own still holding its output is not said to have failed to run.
func TestGhCause(t *testing.T) {
	if ghTimeout != 30*time.Second {
		t.Errorf("gh is bound to %v, its cause says 30 s", ghTimeout)
	}
	for want, err := range map[string]error{
		"did not end within 30 s": fmt.Errorf("gh auth status: %w: %w", errGhBound,
			&execx.ExitError{Name: "gh", Code: -1, Signal: syscall.SIGTERM}),
		"ended, but a process it started still held its output": fmt.Errorf("run gh: %w", exec.ErrWaitDelay),
	} {
		if got := exits.New(exits.CodeGh, nil, "{}", ghCause(err)).Message; got != want {
			t.Errorf("%v: cause %q, want %q", err, got, want)
		}
	}
}

func TestCheckNeedsTheKernel(t *testing.T) {
	for name, change := range map[string]func(*fakeKernel){
		"pidfd":   func(k *fakeKernel) { k.pidfd = errKernel },
		"inotify": func(k *fakeKernel) { k.inotify = errKernel },
	} {
		t.Run(name, func(t *testing.T) {
			w := newGuestWorld(t)
			change(w.kernel)
			wantCode(t, w.check(t, w.stdin()), 78, exits.CodeKernel)
		})
	}
}

// reach: the member client's URL rule, then GET /_matrix/client/versions within 3 s.
func TestCheckReachesTheHomeserver(t *testing.T) {
	if reachTimeout != 3*time.Second {
		t.Errorf("reach waits %v, B says 3 s", reachTimeout)
	}
	t.Run("a plain http URL that is not loopback", func(t *testing.T) {
		w := newGuestWorld(t)
		err := w.check(t, strings.ReplaceAll(w.stdin(), "127.0.0.1", "192.0.2.10"))
		wantCode(t, err, 78, exits.CodeReach)
		// Refused before any request, not a connection that failed: nothing listens there.
		if e, ok := errors.AsType[*exits.Error](err); !ok || !strings.Contains(e.Message, "base_url is not a member URL") {
			t.Errorf("err = %v, want the member URL rule's refusal", err)
		}
	})
	t.Run("a loopback URL needs no CA", func(t *testing.T) {
		w := newGuestWorld(t)
		if err := w.check(t, w.stdin()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("asks versions without a token", func(t *testing.T) {
		w := newGuestWorld(t)
		if err := w.check(t, w.stdin()); err != nil {
			t.Fatal(err)
		}
		reqs := w.srv.Requests()
		if len(reqs) != 1 || !strings.HasSuffix(reqs[0].Path, "/_matrix/client/versions") {
			t.Errorf("requests %+v", reqs)
		}
	})
	t.Run("down", func(t *testing.T) {
		w := newGuestWorld(t)
		stdin := w.stdin()
		if err := w.srv.Stop(); err != nil {
			t.Fatal(err)
		}
		wantCode(t, w.check(t, stdin), 78, exits.CodeReach)
	})
}

func TestLinuxKernel(t *testing.T) {
	var k LinuxKernel
	if err := k.Pidfd(); err != nil {
		t.Errorf("pidfd: %v", err)
	}
	if err := k.Inotify(t.TempDir()); err != nil {
		t.Errorf("inotify: %v", err)
	}
	if err := k.Inotify(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("a watch on nothing")
	}
}

// loopDir is a directory in dir holding a link that points at itself, so a path below it cannot
// be looked at (ELOOP) though nothing says it is absent.
func loopDir(t *testing.T, dir string) string {
	t.Helper()
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	return loop
}

// A PATH directory that cannot be looked at is a failure to look, not a program that is absent
// from it: the check refuses and says so, though a later directory holds the program.
func TestCheckRefusesAPathDirectoryItCannotLookAt(t *testing.T) {
	w := newGuestWorld(t)
	w.system[0] = filepath.Join(loopDir(t, w.home), "bin")
	err := w.check(t, w.stdin())
	wantCode(t, err, 78, exits.CodeGh)
	if !strings.Contains(err.Error(), "could not be looked at") {
		t.Errorf("err = %v, want it to say the path could not be looked at", err)
	}
}
