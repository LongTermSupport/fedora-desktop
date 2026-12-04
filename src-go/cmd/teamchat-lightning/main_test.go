package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning/watch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestRunReadsTheArgumentsAndStdin(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(t.Context(), nil, strings.NewReader(""), &out, &errOut); code != term.ExitUsage || out.Len() != 0 {
		t.Fatalf("no arguments: exit %d stdout %q", code, out.String())
	}
	errOut.Reset()
	// Refused either way: as root before the list is read, as anyone else for the list.
	if code := run(t.Context(), []string{"check"}, strings.NewReader("{"), &out, &errOut); code != term.ExitConfig ||
		!strings.HasPrefix(errOut.String(), "teamchat-lightning: ") {
		t.Fatalf("a bad list: exit %d stderr %q", code, errOut.String())
	}
}

// watch is given the real /proc and ends with 0 once its context is stopped (as root it is
// refused instead).
func TestRunWatchesTheRealProcUntilStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, errOut bytes.Buffer
	want := term.ExitOK
	if os.Geteuid() == 0 {
		want = term.ExitConfig
	}
	if code := run(ctx, []string{"watch"}, strings.NewReader(""), &out, &errOut); code != want || out.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

// The watch is given the tripwire's world as v1's is (Plan 00268 Task 1.8, issue 541): without
// it a v2 team's tripwire file ends every look with an error.
func TestTheWatchHasTheTripwiresWorld(t *testing.T) {
	env := app(t.Context(), []string{"watch"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}).Watch
	if env == nil || env.Cgroup == nil || env.Pause == nil {
		t.Fatalf("the watch environment lacks the tripwire's world: %+v", env)
	}
	if _, ok := env.Signal.(watch.Pidfd); !ok {
		t.Fatalf("the signaller is %T, not watch.Pidfd", env.Signal)
	}
}

func TestPasswdHomeIsTheUsersHome(t *testing.T) {
	home, err := passwdHome(os.Geteuid())
	if err != nil || !strings.HasPrefix(home, "/") {
		t.Fatalf("home %q, %v", home, err)
	}
	if _, err := passwdHome(-2); err == nil {
		t.Fatal("a uid with no passwd entry has a home")
	}
}

// reopen is given its world: with no record it opens nothing and passes (as root it is refused).
// close is not run here: on a desktop it would quit the tester's own Lightning.
func TestRunReopenHasItsWorld(t *testing.T) {
	var out, errOut bytes.Buffer
	want := term.ExitOK
	if os.Geteuid() == 0 {
		want = term.ExitConfig
	}
	record := filepath.Join(t.TempDir(), "none")
	if code := run(t.Context(), []string{"reopen", "--record", record}, strings.NewReader(""), &out, &errOut); code != want || out.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}
