package restart

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/shutdown"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// v2Finder answers shutdown's finding of the v2 team's sessions.
type v2Finder struct{ found shutdown.V2Found }

func (f v2Finder) ResolveV2(_ context.Context, _ *board.Snapshot, _ string) shutdown.V2Found {
	return f.found
}

// v2Closer ends the sessions it is asked to close as a closed session ends: its tmux session is
// gone and its trampoline has removed its record. outcome says how each close went.
type v2Closer struct {
	m       *machine
	outcome sessclose.Outcome
	note    string
	closed  []sessclose.Target
}

func (c *v2Closer) Limits() sessclose.Waits { return sessclose.Waits{} }

func (c *v2Closer) Close(_ context.Context, targets []sessclose.Target) []sessclose.Result {
	var out []sessclose.Result
	for _, t := range targets {
		c.closed = append(c.closed, t)
		if c.outcome == sessclose.Exited {
			c.m.find(t.Name).live = false
			if err := os.Remove(filepath.Join(c.m.Root, "home/.local/state/ccy/sessions", t.Name)); err != nil {
				c.m.t.Error(err)
			}
		}
		out = append(out, sessclose.Result{Name: t.Name, Outcome: c.outcome, Note: c.note})
	}
	return out
}

const v2Session = "ccy-v2"

// v2World is the machine with the v2 team ops, whose one host seat is held by session ccy-v2
// (recorded, with a conversation, running on ccy's tmux), and the closer that ends sessions.
type v2World struct {
	*machine
	closer *v2Closer
	// neverHeld is a restarted session whose seat lock is never held again.
	neverHeld bool
}

func newV2World(t *testing.T) *v2World {
	t.Helper()
	m := newMachine(t)
	m.WriteV2Status(t, teamtest.V2Team, true)
	m.On("systemctl is-active teamchat-server@"+teamtest.V2Team+".service", "active\n", 0)
	m.sessions = append(m.sessions, &session{name: v2Session, prefix: "ccy", seat: "9", live: true})
	m.record(v2Session, "ccy", "9@"+teamtest.V2Team)
	m.converse(v2Session, "ccy")
	m.r.V2 = v2Finder{shutdown.V2Found{Sessions: []shutdown.V2Session{{
		Name: v2Session, Handle: "proj.9+local.podman", Where: "seat proj.9+local.podman, its ccy session on this host",
	}}}}
	closer := &v2Closer{m: m, outcome: sessclose.Exited}
	m.r.Closer = closer
	m.r.SeatStore = func() (paths.Store, error) { return paths.Store{}, nil }
	w := &v2World{machine: m, closer: closer}
	m.r.Keeper = func(_ paths.Store, name paths.SessionName, _ paths.TeamID) (seat.Keeper, error) {
		if s := m.find(name.String()); s != nil && s.live && !w.neverHeld {
			return seat.KeeperRunning, nil
		}
		return seat.KeeperEnded, nil
	}
	return w
}

// A v2 team's host session is closed as a person would close it, then started again from its
// record, resuming its conversation by id with its seats; the restart is done once its seat lock
// is held again.
func TestAV2SessionIsClosedThenStartedResumingItsConversation(t *testing.T) {
	w := newV2World(t)
	if got := w.run(teamtest.V2Team, "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, w.ErrOut.String())
	}
	closed := w.closer.closed
	if len(closed) != 1 || closed[0].Name != v2Session || closed[0].NoCompact || closed[0].Guest != nil {
		t.Fatalf("closed %+v", closed)
	}
	id := conversationOf(v2Session)
	want := "env CCY_SESSION_RESTORE=1 /x/ccy --teams 9@ops --supervise --resume " + id
	if !slices.Equal(w.started, []string{want}) {
		t.Fatalf("started %q, want %q", w.started, want)
	}
	w.errHas(t,
		"Team ops: 1 session to restart.",
		"  ccy-v2   seat proj.9+local.podman (proj.9+local.podman) in ~/proj: running, so it is closed (compacted, then /exit) and started again, resuming its conversation",
		"✓ ccy-v2: closed, then started, resuming conversation "+id+"; seat proj.9+local.podman@ops held",
		"ops: 1 restarted, 0 failed, 0 left as they are.",
	)
}

// A session whose close does not complete is never started: it stays as it is, and the failure
// says why.
func TestAV2SessionThatDoesNotCloseIsNotStarted(t *testing.T) {
	w := newV2World(t)
	w.closer.outcome, w.closer.note = sessclose.Failed, "its compaction did not complete within 600 s"
	if got := w.run(teamtest.V2Team, "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d\n%s", got, w.ErrOut.String())
	}
	w.errHas(t, "✗ ccy-v2: not closed, so not started again: its compaction did not complete within 600 s",
		"ops: 0 restarted, 1 failed, 0 left as they are.")
	if len(w.started) != 0 {
		t.Fatalf("started %q", w.started)
	}
}

// A session with no record to start again from is not closed: closing it would end it for good.
func TestAV2SessionWithNoRecordIsNotClosed(t *testing.T) {
	w := newV2World(t)
	if err := os.Remove(filepath.Join(w.Root, "home/.local/state/ccy/sessions", v2Session)); err != nil {
		t.Fatal(err)
	}
	if got := w.run(teamtest.V2Team, "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d\n%s", got, w.ErrOut.String())
	}
	w.errHas(t, "✗ ccy-v2: its session record could not be read: ")
	if len(w.closer.closed) != 0 {
		t.Fatalf("closed %+v", w.closer.closed)
	}
}

// A closed session whose seat is not held again within the wait fails, naming the seat and what
// its screen shows.
func TestAV2SessionWhoseSeatIsNotHeldAgainFails(t *testing.T) {
	w := newV2World(t)
	w.neverHeld = true
	if got := w.run(teamtest.V2Team, "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d\n%s", got, w.ErrOut.String())
	}
	w.errHas(t, "✗ ccy-v2: started, but seat proj.9+local.podman@ops is not held 180 s after, and its screen shows no question ccy knows; attach it (ccy-sessions)")
}

// An LXC seat's session is left out and named (restart it in its container), a member on another
// machine or with no session is named too, and none of them is closed.
func TestAV2TeamsOtherMembersAreLeftOutAndNamed(t *testing.T) {
	w := newV2World(t)
	w.r.V2 = v2Finder{shutdown.V2Found{
		Sessions:  []shutdown.V2Session{{Name: "lxc-seat", Handle: "proj.1+desk.lxc", Where: "container box", Guest: &sessclose.Guest{Session: "agent", Where: "container box"}}},
		Unreached: []shutdown.V2Note{{Member: "far.1+other.podman", Why: "not reachable from here"}},
		Idle:      []shutdown.V2Note{{Member: "idle.2+local.podman", Why: "no session running on this host"}},
	}}
	if got := w.run(teamtest.V2Team, "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, w.ErrOut.String())
	}
	w.errHas(t, "Left out:",
		"  proj.1+desk.lxc   an LXC container's agent: restart it inside its container",
		"  far.1+other.podman   not reachable from here",
		"  idle.2+local.podman   no session running on this host")
	if len(w.closer.closed) != 0 {
		t.Fatalf("closed %+v", w.closer.closed)
	}
}

// With no terminal the restart is confirmed with --yes alone, and nothing is closed before.
func TestAV2RestartWithNoTerminalNeedsYes(t *testing.T) {
	w := newV2World(t)
	if got := w.run(teamtest.V2Team); got != term.ExitUsage {
		t.Fatalf("exit %d", got)
	}
	w.errHas(t, "confirm it with --yes when there is no terminal")
	if len(w.closer.closed) != 0 {
		t.Fatalf("closed %+v", w.closer.closed)
	}
}
