package seatsoak

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc"
)

// world is a fake host: its LXC, and the seat's daemon as each side sees it.
type world struct {
	fake        *execx.Fake
	listed      string // lxc-ls -1
	hostUIDFree bool
	attachPIDs  []int // the PID the maintenance command sees, call by call (0: NOT RUNNING)
	sessionPIDs []int
	attach      int
	session     int
	stdin       map[string]string // what each file write was given, by path
	envBlind    bool              // the seeded env file reads back empty
}

func envFile() string { return Checkout + "/" + lxc.DaemonEnvFile }

func newWorld() *world {
	return &world{fake: &execx.Fake{}, hostUIDFree: true, stdin: map[string]string{}}
}

func status(pid int) string {
	if pid == 0 {
		return "Daemon: NOT RUNNING\nSocket: /x.sock\n"
	}
	return fmt.Sprintf("Daemon: RUNNING\nPID: %d\nSocket: /x.sock (exists)\n", pid)
}

func next(pids []int, i *int) int {
	pid := pids[min(*i, len(pids)-1)]
	*i++
	return pid
}

func (w *world) install() {
	w.fake.OnFunc([]string{"sudo", "-n", "getent"}, func(execx.Cmd) (execx.Result, error) {
		if w.hostUIDFree {
			return execx.Result{ExitCode: 2}, nil
		}
		return execx.Result{Stdout: []byte("<user>:x:2531:2531::/home/<user>:/bin/bash\n")}, nil
	})
	w.fake.OnFunc([]string{"sudo", "-n", "lxc-ls"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{Stdout: []byte(w.listed)}, nil
	})
	for _, tool := range []string{"lxc-create", "lxc-start", "lxc-wait", "lxc-destroy"} {
		w.fake.On([]string{"sudo", "-n", tool}, execx.Result{})
	}
	w.fake.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{Stdout: []byte("192.0.2.5\n")})
	w.fake.OnFunc([]string{"sudo", "-n", "lxc-attach"}, func(c execx.Cmd) (execx.Result, error) {
		line := strings.Join(c.Args, " ")
		switch {
		case strings.HasSuffix(line, " status"):
			return execx.Result{Stdout: []byte(status(next(w.attachPIDs, &w.attach)))}, nil
		case strings.Contains(line, "session-status.txt"):
			return execx.Result{Stdout: []byte(status(next(w.sessionPIDs, &w.session)))}, nil
		case strings.Contains(line, `cat >"$0"`):
			text, err := io.ReadAll(c.Stdin)
			if err != nil {
				return execx.Result{}, err
			}
			w.stdin[c.Args[len(c.Args)-1]] = string(text)
		case strings.Contains(line, "cat "+envFile()) && !w.envBlind:
			return execx.Result{Stdout: []byte(w.stdin[envFile()])}, nil
		case strings.Contains(line, "rm -f "+envFile()):
			delete(w.stdin, envFile())
		}
		return execx.Result{}, nil
	})
}

func config(log io.Writer) Config {
	return Config{Release: "44", Arch: "arm64", CloneURL: "https://example.com/repo.git", Soak: 120 * time.Second, Every: 10 * time.Second, Ready: 30 * time.Second, Log: log}
}

func deps(w *world) Deps {
	return Deps{Root: &sudo.Sudo{Runner: w.fake}, Sleep: func(context.Context, time.Duration) error { return nil }}
}

func TestRunPassesADaemonThatStaysUpAndDestroysTheContainer(t *testing.T) {
	w := newWorld()
	w.attachPIDs = []int{0, 77}
	w.sessionPIDs = []int{77}
	w.install()
	var log bytes.Buffer
	if err := Run(context.Background(), deps(w), config(&log)); err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	if !w.fake.Called("sudo -n lxc-destroy -n " + Container + " -f") {
		t.Error("the container was not destroyed")
	}
	if w.session < 13 || w.attach < 14 {
		t.Errorf("sampled %d times in the session and %d from lxc-attach, want 13 each over 120 s", w.session, w.attach-1)
	}
	unit := w.stdin["/etc/systemd/system/"+unitName()]
	for _, want := range []string{"Environment=XDG_RUNTIME_DIR=/run/teamchat-session-", "User=" + Agent, "new-session -d -s soak " + Checkout + "/" + sessionScript} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q:\n%s", want, unit)
		}
	}
	if !strings.Contains(w.stdin[Checkout+"/"+sessionScript], "bash .claude/provision.sh") {
		t.Errorf("the session script does not provision the daemon:\n%s", w.stdin[Checkout+"/"+sessionScript])
	}
}

func TestRunFailsADaemonThatIsReplacedAndStillDestroys(t *testing.T) {
	w := newWorld()
	w.attachPIDs = []int{77}
	w.sessionPIDs = []int{77, 77, 78}
	w.install()
	err := Run(context.Background(), deps(w), config(io.Discard))
	if !errors.Is(err, ErrUnstable) {
		t.Fatalf("got %v, want ErrUnstable", err)
	}
	if !w.fake.Called("sudo -n lxc-destroy") {
		t.Error("the container was not destroyed after a failure")
	}
}

func TestRunFailsADaemonThatNeverStarts(t *testing.T) {
	w := newWorld()
	w.attachPIDs = []int{0}
	w.install()
	err := Run(context.Background(), deps(w), config(io.Discard))
	if !errors.Is(err, ErrNotReady) {
		t.Fatalf("got %v, want ErrNotReady", err)
	}
	if !w.fake.Called("sudo -n lxc-destroy") {
		t.Error("the container was not destroyed after a failure")
	}
}

func TestRunRefusesBeforeMakingAnything(t *testing.T) {
	for name, set := range map[string]func(*world){
		"container exists": func(w *world) { w.listed = "other\n" + Container + "\n" },
		"uid is a host's":  func(w *world) { w.hostUIDFree = false },
	} {
		w := newWorld()
		set(w)
		w.install()
		if err := Run(context.Background(), deps(w), config(io.Discard)); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: got %v, want ErrRefused", name, err)
		}
		if w.fake.Called("sudo -n lxc-create") || w.fake.Called("sudo -n lxc-destroy") {
			t.Errorf("%s: a container was made or destroyed", name)
		}
	}
}

func TestRunRefusesASoakShorterThanTwoMinutes(t *testing.T) {
	w := newWorld()
	w.install()
	c := config(io.Discard)
	c.Soak = time.Minute
	if err := Run(context.Background(), deps(w), c); !errors.Is(err, ErrRefused) {
		t.Fatalf("got %v, want ErrRefused", err)
	}
}

func TestRunStopsWhenAStepFails(t *testing.T) {
	w := newWorld()
	w.install()
	w.fake.On([]string{"sudo", "-n", "lxc-start"}, execx.Result{ExitCode: 1})
	if err := Run(context.Background(), deps(w), config(io.Discard)); err == nil {
		t.Fatal("a failed lxc-start passed")
	}
	if !w.fake.Called("sudo -n lxc-destroy") || w.fake.Called("sudo -n lxc-attach") {
		t.Error("want the half-made container destroyed and nothing attached")
	}
}

func TestRunFailsAContainerWithNoAddress(t *testing.T) {
	w := newWorld()
	w.install()
	w.fake.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{})
	if err := Run(context.Background(), deps(w), config(io.Discard)); err == nil || !strings.Contains(err.Error(), "IPv4") {
		t.Fatalf("got %v, want no IPv4 address", err)
	}
}

func TestRunWaitsThroughUnreadableStatusWhileProvisioning(t *testing.T) {
	w := newWorld()
	w.attachPIDs = []int{77}
	w.sessionPIDs = []int{77}
	w.install()
	calls := 0
	w.fake.OnFunc([]string{"sudo", "-n", "lxc-attach"}, func(c execx.Cmd) (execx.Result, error) {
		if strings.HasSuffix(strings.Join(c.Args, " "), " status") {
			calls++
			if calls == 1 {
				return execx.Result{Stdout: []byte("no venv yet\n"), ExitCode: 1}, nil
			}
			return execx.Result{Stdout: []byte(status(77))}, nil
		}
		if strings.Contains(strings.Join(c.Args, " "), "session-status.txt") {
			return execx.Result{Stdout: []byte(status(77))}, nil
		}
		if strings.Contains(strings.Join(c.Args, " "), "cat "+envFile()) {
			return execx.Result{Stdout: []byte(staleEnv)}, nil
		}
		return execx.Result{}, nil
	})
	if err := Run(context.Background(), deps(w), config(io.Discard)); err != nil {
		t.Fatal(err)
	}
}

func TestHostConfigReadsTheHostsFedora(t *testing.T) {
	c, err := HostConfig("NAME=\"Fedora Linux\"\nVERSION_ID=44\n", "arm64", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.Release != "44" || c.Arch != "arm64" || c.Soak < MinSoak || c.CloneURL != CloneURL {
		t.Errorf("got %+v", c)
	}
	if _, err := HostConfig("NAME=x\n", "amd64", io.Discard); !errors.Is(err, ErrRefused) {
		t.Errorf("no VERSION_ID: got %v", err)
	}
}

// Issue #531's root cause: a stale daemon env file. The soak seeds one in the real checkout and
// fails unless the seat check refuses it; it removes it before the session starts.
func TestRunSeedsAStaleDaemonEnvAndRemovesItAfterTheCheckRefusesIt(t *testing.T) {
	w := newWorld()
	w.attachPIDs = []int{77}
	w.sessionPIDs = []int{77}
	w.install()
	if err := Run(context.Background(), deps(w), config(io.Discard)); err != nil {
		t.Fatal(err)
	}
	if _, left := w.stdin[envFile()]; left {
		t.Errorf("the seeded env file was left in the checkout: %q", w.stdin[envFile()])
	}
}

func TestRunFailsWhenTheSeededStaleEnvIsNotCaught(t *testing.T) {
	w := newWorld()
	w.envBlind = true
	w.attachPIDs = []int{77}
	w.sessionPIDs = []int{77}
	w.install()
	if err := Run(context.Background(), deps(w), config(io.Discard)); !errors.Is(err, ErrStaleEnvMissed) {
		t.Fatalf("got %v, want ErrStaleEnvMissed", err)
	}
	if _, placed := w.stdin["/etc/systemd/system/"+unitName()]; placed {
		t.Error("the session unit was placed after the check missed the stale env file")
	}
}
