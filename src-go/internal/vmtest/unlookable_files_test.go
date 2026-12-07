package vmtest

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// loopAt replaces rel under the lab home with a symbolic link to itself, so a stat of it fails
// with ELOOP (as root too): a file that is there but cannot be looked at.
func loopAt(t *testing.T, k *kit, rel string) string {
	t.Helper()
	p := k.path(rel)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Symlink(p, p); err != nil {
		t.Fatal(err)
	}
	return p
}

// wantLookFailure holds that a refusal names the path as one that could not be looked at, and
// does not say it is absent, undeployed or unreadable.
func wantLookFailure(t *testing.T, k *kit, path string) {
	t.Helper()
	k.wantErr("cannot look at " + path)
	for _, wrong := range []string{"is absent", "deploy the lab", "no checker", "prepares nothing"} {
		if strings.Contains(k.err.String(), wrong) {
			t.Fatalf("a file that cannot be looked at was reported as %q: %s", wrong, k.err.String())
		}
	}
}

// A required file the lab cannot look at is a failure naming it, never the absent-file refusal.
func TestAFileTheLabCannotLookAtIsNotAnAbsentOne(t *testing.T) {
	t.Run("the manifest", func(t *testing.T) {
		k := newKit(t)
		p := loopAt(t, k, manifestFile)
		k.wantCode(k.run("ensure-base", "server-fast"), term.ExitFailure)
		wantLookFailure(t, k, p)
	})
	t.Run("a base record of a run", func(t *testing.T) {
		k := runKit(t, "pass")
		p := loopAt(t, k, "bases/server-fast-44/base.json")
		k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
		wantLookFailure(t, k, p)
	})
	t.Run("a base record of a member", func(t *testing.T) {
		k := memberKit(t)
		p := loopAt(t, k, "bases/server-fast-44/base.json")
		k.wantCode(k.run("member-up", "m1", "server-fast"), term.ExitFailure)
		wantLookFailure(t, k, p)
	})
}

// ensure-base decides to rebuild from whether the base is on disk: a base disk it cannot look at
// must not start a rebuild over it.
func TestEnsureBaseDoesNotRebuildOverADiskItCannotLookAt(t *testing.T) {
	k := memberKit(t)
	p := loopAt(t, k, "bases/server-fast-44/base.qcow2")
	k.wantCode(k.run("ensure-base", "server-fast"), term.ExitFailure)
	wantLookFailure(t, k, p)
	if k.count("virt-install") != 0 || k.count("curl ") != 0 {
		t.Fatalf("a rebuild started over a disk that could not be looked at: %v", k.lines("virt-install"))
	}
}

// A scenario's own checker that cannot be looked at is not passed over for its profile's.
func TestAnOwnCheckerThatCannotBeLookedAtIsNotPassedOver(t *testing.T) {
	k := runKit(t, "pass")
	k.write("guest-acceptance-server-fast-provision.bash", "own checker\n")
	p := loopAt(t, k, "guest-acceptance-server-fast-provision.bash")
	k.wantCode(k.run("run", "server-fast-provision"), term.ExitFailure)
	wantLookFailure(t, k, p)
	if k.count("virt-install") != 0 {
		t.Fatal("the run booted with the profile's checker over the scenario's own")
	}
}

// A fixture the harness cannot look at is not "no fixture": the scenario is not run unprepared.
func TestAFixtureThatCannotBeLookedAtIsNotNoFixture(t *testing.T) {
	k, r := prepareFixture(t, "", 0)
	p := loopAt(t, k, "guest-prepare-scen.bash")
	err := r.prepare(context.Background())
	if err == nil || !strings.Contains(err.Error(), "cannot look at "+p) {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(transcriptOf(t, r), "prepares nothing") {
		t.Fatalf("the unlookable fixture was said to be none: %s", transcriptOf(t, r))
	}
}
