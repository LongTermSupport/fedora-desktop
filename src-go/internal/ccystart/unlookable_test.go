package ccystart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// loopAt makes dir a symlink to itself, so a stat of anything under it fails with ELOOP: a path
// that cannot be looked at, which is not a path that is not there.
func loopAt(t *testing.T, dir string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(dir), dir); err != nil {
		t.Fatal(err)
	}
}

// A file the launch must look at, and cannot, is refused saying so; it is never taken for a
// file that is not there (a missing supervisor is launched without, or named as missing).
func TestAFileThatCannotBeLookedAtIsRefusedNotTakenForMissing(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		loop string
	}{
		{name: "the teamchat membership", env: v2(envNoSup, "1"), loop: "run-teamchat-membership"},
		{name: "the default supervisor", env: with(), loop: "ws"},
		{name: "a supervisor the wrapper runs", env: with(envWrapper, "python3 {d}/loop/claude-supervise.py --arm --"), loop: "loop"},
		{name: "a script the wrapper hands python", env: with(envWrapper, "python3 {d}/loop/script --"), loop: "loop"},
		{name: "the lifecycle plugin", env: with(envWrapper, supArmed, "CCY_LIFECYCLE_MAX_AGE_SECONDS", "60"), loop: "plugins"},
		// A bus seat's relaunch plugin that cannot be looked at is an unreadable file of the image,
		// not an absent one (which only warns), so the launch is refused too.
		{name: "the lifecycle plugin of a bus seat", env: v2(envWrapper, supArmed), loop: "plugins"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			loopAt(t, filepath.Join(f.dir, c.loop))
			got := f.goRun(t, c.env, []string{"claude"})
			if got.code != int(term.ExitFailure) || got.argv != nil {
				t.Fatalf("not refused: %+v", got)
			}
			if !strings.Contains(got.stderr, "cannot look at") {
				t.Errorf("stderr %q does not say it could not look", got.stderr)
			}
		})
	}
}
