package sessions

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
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

// The other paths of the seat check (Plan 00266 Phase B review, 261203): a teamchat team with a
// status record but no seat in this checkout's pool is seat-not-declared (only a team with neither
// is agent-bus's); a team named alone whose pool has only the other kind is seat-wrong-kind; a cc
// record on a host seat passes the seat check; and seats that cannot be judged (the team's status
// unreadable) are refused, saying so.
func TestRestoreSeatCheckJudgesEveryPath(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	w := newSeatWorld(t, h)
	w.seat(t, "repo.1+site.podman")
	w.roles["repo.1+site.podman"] = "dev"
	recordOnly(t, h, registry.Record{
		Name: "ccy-gamma", Dir: w.checkout, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true, Compose: "declined", FreshIfNoConversation: true,
		Args: []string{"--teams", "1@gamma"},
	})
	for name, teams := range map[string]string{"cc-host": "2@alpha", "cc-team": "alpha"} {
		recordOnly(t, h, registry.Record{
			Name: name, Dir: w.checkout, Launcher: "/launch/cc", Prefix: "cc", Restore: true, FreshIfNoConversation: true,
			Args: []string{"--teams", teams, "--bus"},
		})
	}
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	want := "cc-host UNRESTORABLE seat-not-declared\ncc-team UNRESTORABLE seat-wrong-kind\nccy-gamma UNRESTORABLE seat-not-declared\n"
	if h.stdout() != want {
		t.Fatalf("stdout %q, want %q", h.stdout(), want)
	}
	contains(t, "why", h.stderr(),
		"ccy-gamma cannot be restored: this checkout has no seat of team gamma",
		"cc-team cannot be restored: this checkout has no host seat of team alpha for a cc launch")
	w.seat(t, "repo.2+site.host")
	h.out.Reset()
	h.errOut.Reset()
	h.app.TeamStatus = func(paths.TeamID) (status.Record, bool, error) {
		return status.Record{}, false, errors.New("status unreadable")
	}
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	if strings.Contains(h.stdout(), "cc-host UNRESTORABLE seat-") || !strings.Contains(h.stdout(), "ccy-gamma UNRESTORABLE seat-not-declared") {
		t.Fatalf("a cc record on a host seat, and an unjudged team: stdout %q", h.stdout())
	}
	contains(t, "why", h.stderr(), "ccy-gamma cannot be restored: its seats 1@gamma could not be judged: status unreadable")
}
