package shutdown

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// ResolveV2 is what shutdown finds of a v2 team on this machine, as data another flow can act on:
// a host seat's live session, with no guest, and each member it cannot reach, with why.
func TestResolveV2NamesTheHostSessionAndWhatItCannotReach(t *testing.T) {
	m := newMachine(t)
	m.withV2(lxcstate.StatusJoined, "", teamtest.V2Member(v2HostHandle, "podman", false), teamtest.V2Member(v2OtherHandle, "podman", false))
	m.withContainers(false)
	m.withV2HostSession()
	snap, err := m.s.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	found := m.s.ResolveV2(t.Context(), snap, teamtest.V2Team)
	if len(found.Sessions) != 1 {
		t.Fatalf("sessions %+v", found.Sessions)
	}
	got := found.Sessions[0]
	if got.Name != "ccy-v2host" || got.Handle != v2HostHandle || got.Guest != nil || got.Where == "" {
		t.Errorf("session %+v", got)
	}
	if !slices.ContainsFunc(found.Unreached, func(n V2Note) bool { return n.Member == v2OtherHandle && n.Why == whyV2Elsewhere }) {
		t.Errorf("unreached %+v", found.Unreached)
	}
}

// A seat of an LXC container that runs is a session with a guest to type into.
func TestResolveV2GivesAnLxcSeatsGuest(t *testing.T) {
	m := newMachine(t)
	m.withV2(lxcstate.StatusJoined, "")
	m.withContainers(true)
	m.withV2Session()
	snap, err := m.s.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	found := m.s.ResolveV2(t.Context(), snap, teamtest.V2Team)
	if len(found.Sessions) == 0 {
		t.Fatalf("no session found: %+v", found)
	}
	for _, s := range found.Sessions {
		if s.Guest == nil || s.Guest.Session == "" || s.Guest.Tmux == nil {
			t.Errorf("an LXC seat with no guest: %+v", s)
		}
	}
}
