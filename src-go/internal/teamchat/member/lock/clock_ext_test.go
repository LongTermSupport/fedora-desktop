package lock_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/clock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/homefs"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/lock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// The kit clock meets teamchat's seams it stands in for, structurally: clock imports none of
// them, and as a kit package it may not (project_repo_boundary), so teamchat asserts it here.
var (
	_ lock.Clock   = clock.Clock(nil)
	_ matrix.Clock = clock.Clock(nil)
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// lock's three tries, 50 ms apart, run on the fake: the acquire sleeps twice, then is busy.
func TestTheFakeDrivesLocksThreeTries(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	check(t, os.Mkdir(home, 0o700))
	root, err := homefs.Open(home, homefs.Private)
	check(t, err)
	t.Cleanup(func() { check(t, root.Close()) })
	layout, err := paths.HomeLayout(home, home+"/runtime")
	check(t, err)
	runID, err := paths.ParseRunID("0123456789abcdef")
	check(t, err)
	run := layout.Run(runID)
	check(t, root.MkdirAll(run.Dir()))
	f := clock.NewFake(0, 0)
	held, err := lock.TakeLink(t.Context(), f, root, run)
	check(t, err)
	t.Cleanup(func() { check(t, held.Release()) })

	done := make(chan error, 1)
	go func() {
		second, err := lock.TakeLink(t.Context(), f, root, run)
		if err == nil {
			err = errors.Join(errors.New("taken twice"), second.Release())
		}
		done <- err
	}()
	for range 2 {
		check(t, f.AwaitDue(t.Context(), 50*time.Millisecond))
		f.Advance(50 * time.Millisecond)
	}
	if err := <-done; !errors.Is(err, lock.ErrBusy) {
		t.Fatalf("got %v, want busy after three tries", err)
	}
	if f.Boot() != 100*time.Millisecond {
		t.Fatalf("waited %v, want two gaps", f.Boot())
	}
}
