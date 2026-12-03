package board

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
)

// lxcLive fakes the live container questions the board asks as root without a prompt: every
// container, then the running ones.
func lxcLive(h rig, all, running string) {
	h.Host.LookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	h.On("sudo -n lxc-ls -1", all, 0)
	h.On("sudo -n lxc-ls -1 --running", running, 0)
}

// Plan 00209 Task 7.4: an LXC member whose container is stopped now reads offline from the
// container, though the status record, written at the last health check, still has its session
// on the bus.
func TestAStoppedContainerReadsOfflineAlthoughTheRecordSaysOnline(t *testing.T) {
	h := populated(t)
	h.WriteV2Status(t, teamtest.V2Team, true, teamtest.V2Member(v2Box, status.KindLXC, true))
	h.WriteV2Lxc(t, teamtest.V2Team, teamtest.V2Seat(t, "box", "agent", "/srv/proj", 1, v2Box, "joined", ""))
	h.On("systemctl is-active teamchat-server@"+teamtest.V2Team+".service", "active\n", 0)
	lxcLive(h, "box\n", "")
	box := onlyRowOf(t, collectRows(t, h), v2Box)
	if !strings.HasPrefix(box.State, "enrolled, offline: its container is stopped") || strings.Contains(box.State, "on the bus") {
		t.Fatalf("state %q shows the record, not the container", box.State)
	}
	if !strings.Contains(box.Where, "container box is stopped") {
		t.Fatalf("where %q", box.Where)
	}
}

// A running container keeps the record's reading of its session, which says what it is.
func TestARunningContainerKeepsTheRecordsReadingOfItsSession(t *testing.T) {
	h := populated(t)
	withV2Team(t, h)
	box := onlyRowOf(t, collectRows(t, h), v2Box)
	if box.State != "enrolled, on the bus at the last health check" {
		t.Fatalf("state %q", box.State)
	}
}

// A container the host does not have at all is said, not read as running.
func TestAContainerTheHostDoesNotHaveReadsOffline(t *testing.T) {
	h := populated(t)
	withV2Team(t, h)
	h.On("sudo -n lxc-ls -1", "other\n", 0)
	h.On("sudo -n lxc-ls -1 --running", "other\n", 0)
	box := onlyRowOf(t, collectRows(t, h), v2Box)
	if !strings.Contains(box.State, "offline: its container is not on this host") {
		t.Fatalf("state %q", box.State)
	}
}

// With sudo wanting a password the board asks nothing: the record's reading stands, and the row
// says the container was not read.
func TestWithoutSudoTheRecordStandsAndSaysItWasNotRead(t *testing.T) {
	h := populated(t)
	withV2Team(t, h)
	h.OnErr("sudo -n lxc-ls", "sudo: a password is required\n", 1)
	box := onlyRowOf(t, collectRows(t, h), v2Box)
	if !strings.Contains(box.State, "on the bus at the last health check") || !strings.Contains(box.Where, "container state not read: sudo wants a password") {
		t.Fatalf("row %+v", box)
	}
}
