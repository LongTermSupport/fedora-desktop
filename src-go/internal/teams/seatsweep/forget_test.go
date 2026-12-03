package seatsweep

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// free puts a free pool seat of team in the checkout of key.
func (w *world) free(key paths.CheckoutKey, team, name string) paths.PoolSeat {
	w.t.Helper()
	pool := w.store.PoolSeat(key, mustTeam(w.t, team), mustSeat(w.t, name))
	w.write(pool.Bundle(), "{}")
	return pool
}

// Plan 00265 R75: `seats forget <team>` takes every free pool seat of a retired team out of the
// working directory's checkout, one line each, so no chooser offers the team again; another
// checkout and another team are untouched, and no server is contacted.
func TestForgetVerbTakesTheTeamsFreeSeatsOut(t *testing.T) {
	w, key := abandonWorld(t)
	a := w.free(key, "dead", seat1)
	b := w.free(key, "dead", seat2)
	other := w.free(w.key("/work/other"), "dead", seat1)
	ops := w.free(key, "ops", seat1)
	if code := w.run("forget", "dead"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}
	want := "forgot seat " + seat1 + " of team dead\nforgot seat " + seat2 + " of team dead\n"
	if w.out.String() != want {
		t.Errorf("stdout %q, want %q", w.out.String(), want)
	}
	if exists(t, a.Dir()) || exists(t, b.Dir()) || !exists(t, other.Dir()) || !exists(t, ops.Dir()) {
		t.Errorf("forgot the wrong seats: dead %v %v, other checkout %v, ops %v", exists(t, a.Dir()), exists(t, b.Dir()), exists(t, other.Dir()), exists(t, ops.Dir()))
	}
}

// A held seat is refused (exit 75), named on stderr, and kept; the free ones are still forgotten.
func TestForgetVerbKeepsAHeldSeat(t *testing.T) {
	w, key := abandonWorld(t)
	held := w.hold(key, "dead", seat1, "s1")
	free := w.free(key, "dead", seat2)
	if code := w.run("forget", "dead"); code != term.ExitBusy {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}
	if !exists(t, held.Held()) || exists(t, free.Dir()) {
		t.Errorf("held kept %v, free forgotten %v", exists(t, held.Held()), !exists(t, free.Dir()))
	}
	if !strings.Contains(w.errOut.String(), "seat "+seat1+" of team dead") || !strings.Contains(w.errOut.String(), "abandon") {
		t.Errorf("stderr %q does not name the held seat and the way on", w.errOut.String())
	}
}

// A team this machine still knows (a status record here, or a session that lists it) is refused
// (78), naming why and the override; --allow-known-team repeating the team forgets it anyway.
func TestForgetVerbRefusesAKnownTeam(t *testing.T) {
	w, key := abandonWorld(t)
	pool := w.free(key, "dead", seat1)
	w.cmd.Status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, true, nil }
	if code := w.run("forget", "dead"); code != term.ExitConfig || !exists(t, pool.Dir()) {
		t.Fatalf("exit %d, seat kept %v: %s", code, exists(t, pool.Dir()), w.errOut.String())
	}
	if msg := w.errOut.String(); !strings.Contains(msg, "status record") || !strings.Contains(msg, "--allow-known-team dead") || !strings.Contains(msg, "forget") {
		t.Errorf("stderr %q", msg)
	}
	if code := w.run("forget", "dead", "--allow-known-team", "dead"); code != term.ExitOK || exists(t, pool.Dir()) {
		t.Fatalf("with the override: exit %d, seat kept %v: %s", code, exists(t, pool.Dir()), w.errOut.String())
	}
}

// Nothing of the team here (78, naming the pool and where to run it) and a usage error (64).
func TestForgetVerbRefusesNothingHereAndUsage(t *testing.T) {
	w, key := abandonWorld(t)
	if code := w.run("forget", "dead"); code != term.ExitConfig || !strings.Contains(w.errOut.String(), w.store.PoolTeam(key, mustTeam(t, "dead"))) {
		t.Fatalf("nothing here: exit %d: %s", code, w.errOut.String())
	}
	for _, args := range [][]string{{"forget"}, {"forget", "Not A Team"}, {"forget", "dead", "extra"}, {"forget", "dead", "--allow-known-team", "ops"}, {"forget", "dead", "--reason", "x"}} {
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d, want 64", args, code)
		}
	}
}
