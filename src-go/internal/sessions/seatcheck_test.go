package sessions

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
)

// Plan 00266 Task B.2, the seats: a restore starts a teamchat record only on seats this checkout
// declares, each of the record's kind (podman for ccy, host for cc, seatchoice.KindOf of its pool
// handle). A seat the pool does not have is seat-not-declared; one of the other kind is
// seat-wrong-kind, naming its launcher and the add of a seat of the record's kind. A team alone is
// judged by whether the pool has a seat of it of the record's kind. A team with no seat in this
// checkout's pool and no status record (an agent-bus team) is not judged here.
func TestRestoreRefusesARecordWhoseSeatsAreNotDeclaredHere(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	w := newSeatWorld(t, h)
	w.seat(t, "repo.1+site.podman")
	w.seat(t, "repo.2+site.host")
	for name, teams := range map[string]string{
		"ccy-good": "1@alpha", "ccy-team": "alpha", "ccy-host": "2@alpha", "ccy-none": "9@alpha", "ccy-v1": "1@beta",
	} {
		recordOnly(t, h, registry.Record{
			Name: name, Dir: w.checkout, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true, Compose: "declined", FreshIfNoConversation: true,
			Args: []string{"--teams", teams},
		})
	}
	recordOnly(t, h, registry.Record{
		Name: "cc-pod", Dir: w.checkout, Launcher: "/launch/cc", Prefix: "cc", Restore: true, FreshIfNoConversation: true,
		Args: []string{"--teams", "1@alpha", "--bus"},
	})
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	want := "cc-pod UNRESTORABLE seat-wrong-kind\nccy-good RESTORABLE\nccy-host UNRESTORABLE seat-wrong-kind\n" +
		"ccy-none UNRESTORABLE seat-not-declared\nccy-team RESTORABLE\nccy-v1 RESTORABLE\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	contains(t, "why", h.stderr(),
		"ccy-host cannot be restored: its seat 2@alpha is a host seat (repo.2+site.host), and this is a ccy (podman) launch",
		"cc-pod cannot be restored: its seat 1@alpha is a podman seat (repo.1+site.podman), and this is a cc (host) launch",
		"ccy-none cannot be restored: its seat 9@alpha is not one of this checkout's seats of team alpha (it has: 1, 2)")
}
