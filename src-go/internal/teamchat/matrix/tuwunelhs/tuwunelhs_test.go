//go:build tuwunel

package tuwunelhs

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fifotest"
)

func TestStartAnswersVersions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), StartLimit)
	defer cancel()
	hs := Start(ctx, t, "example.org")
	if len(hs.RegKey) != 64 {
		t.Fatalf("registration key %d characters, want 64", len(hs.RegKey))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hs.Base+versionsPath, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("versions answered %d", resp.StatusCode)
	}
}

// StartWith places the database where it is told, takes the extra settings, and Signal reaches
// the server's own process: a SIGUSR2 with admin_signal_execute makes Tuwunel's backup 1.
func TestStartWithPlacesTheDatabaseAndSignals(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), StartLimit)
	defer cancel()
	dir := t.TempDir()
	backups := filepath.Join(dir, "backups")
	hs := StartWith(ctx, t, "example.org", Options{
		DatabasePath: filepath.Join(dir, "db"),
		Extra:        fmt.Sprintf("database_backup_path = %q\nadmin_signal_execute = [\"server backup-database\"]\n", backups),
	})
	if hs.Base != "http://"+net.JoinHostPort(Loopback, strconv.Itoa(hs.Port)) {
		t.Fatalf("base %s, port %d", hs.Base, hs.Port)
	}
	if info, err := os.Stat(filepath.Join(dir, "db")); err != nil || !info.IsDir() {
		t.Fatalf("the database is not where it was placed: %v", err)
	}
	if err := hs.Signal(syscall.SIGUSR2); err != nil {
		t.Fatal(err)
	}
	clock := Clock{}
	for {
		if _, err := os.Stat(filepath.Join(backups, "meta", "1")); err == nil {
			return
		}
		if err := clock.Sleep(ctx, 100*time.Millisecond); err != nil {
			t.Fatalf("no backup 1 after the signal: %v", err)
		}
	}
}

// Stop ends the server with the signal given and waits for it; the database can then be opened
// again by a later run, which takes Args (RT2 proves them with --restore-backup). A SIGKILL is
// the test's own, so the cleanup does not report it.
func TestStopThenStartAgainOnTheSamePath(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*StartLimit)
	defer cancel()
	db := filepath.Join(t.TempDir(), "db")
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		hs := StartWith(ctx, t, "example.org", Options{DatabasePath: db})
		if err := hs.Stop(sig); err != nil {
			t.Fatalf("stop by %v: %v", sig, err)
		}
		if hs.answers(ctx) {
			t.Fatalf("the server answers after its stop by %v", sig)
		}
		if err := hs.Stop(sig); err == nil {
			t.Fatalf("a second stop by %v found a server", sig)
		}
	}
	hs := StartWith(ctx, t, "example.org", Options{DatabasePath: db, Args: []string{"-O", "max_request_size=20000000"}})
	if !hs.answers(ctx) {
		t.Fatal("the run with an option does not answer")
	}
}

func TestClockSleepEndsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (Clock{}).Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep = %v", err)
	}
	if (Clock{}).Now().IsZero() {
		t.Fatal("Now is zero")
	}
}

// A process whose environ cannot be looked at because it is another user's (EACCES under
// hidepid) or has exited (ESRCH) is not the server, and the walk passes over it; any other failure
// to look still stops the walk.
func TestNotTheServerIsAnotherUsersOrAGoneProcessOnly(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EACCES, syscall.EPERM, syscall.ESRCH} {
		if !notTheServer(&os.PathError{Op: "lstat", Path: "/proc/1/environ", Err: errno}) {
			t.Errorf("%v: another user's or gone, so not the server", errno)
		}
	}
	if notTheServer(&os.PathError{Op: "lstat", Path: "/proc/1/environ", Err: syscall.EIO}) {
		t.Error("an I/O error is a failure to look, not another user's process")
	}
}

// The process walk opens only a regular environ file: a named pipe in its place is passed over,
// never opened, and a matching process beside it is still found (#195).
func TestProcessesPassesOverAnEnvironThatIsNotARegularFile(t *testing.T) {
	proc := t.TempDir()
	want := "TUWUNEL_CONFIG=/x/config.toml"
	for pid, env := range map[string]string{"100": "A=1\x00" + want + "\x00", "300": "A=1\x00"} {
		if err := os.Mkdir(filepath.Join(proc, pid), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, pid, "environ"), []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(proc, "200"), 0o700); err != nil {
		t.Fatal(err)
	}
	opened := fifotest.Plant(t, filepath.Join(proc, "200", "environ"))
	found, err := processes(proc, []byte(want))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0] != 100 {
		t.Fatalf("found %v, want [100]", found)
	}
	if opened() {
		t.Fatal("the named pipe was opened")
	}
}
