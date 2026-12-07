package link

import (
	"strings"
	"sync"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// holdStateGoroutine holds the engine's state goroutine in a refused add's log line, written on
// it, until the func it returns is called.
func (w *linkWorld) holdStateGoroutine() func() {
	w.t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	w.log.holdAt(func(line string) {
		if strings.Contains(line, "the add was refused") {
			close(entered)
			<-release
		}
	})
	w.send(wire.Msg{Kind: wire.KindRefused, Refused: &wire.Refused{Team: tid(w.t, "bravo"), HolderRun: w.run}}, nil)
	<-entered
	free := sync.OnceFunc(func() {
		w.log.holdAt(nil)
		close(release)
	})
	// Registered after the world's own cleanups, so it runs before them: a failed test's
	// teardown is not held.
	w.t.Cleanup(free)
	return free
}

// rolesTold is whether the engine has told the link a role for every one of n teams.
func (l *link) rolesTold(n int) bool {
	l.mem.mu.Lock()
	defer l.mem.mu.Unlock()
	if !l.mem.known || len(l.mem.teams) != n {
		return false
	}
	for _, t := range l.mem.teams {
		if t.Role == "" {
			return false
		}
	}
	return true
}

// Issue 73: the engine's state goroutine is held busy past SessionStart's 300 ms. The hook still
// answers the frame (without counts), the log names the deadline rather than "context
// canceled", and once the goroutine is free delivery becomes live with no further hook.
func TestBusyStartEndsLive(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	l := w.link()
	coord := "repo.2+host.podman"
	l.eng.SetHealth(a, team.Health{Role: proto.RoleWorker, Coordinator: &coord, Verified: true})
	until(t, func() bool { return l.rolesTold(1) })
	release := w.holdStateGoroutine()
	answered := make(chan [2]string, 1)
	go func() {
		answer, done := w.hookCall(wire.OpHookSessionStart, w.args(wire.OpHookSessionStart))
		answered <- [2]string{answer, done}
	}()
	// The hook tells the keeper its token once the facts are accepted, just before the engine.
	w.awaitKind(wire.KindToken)
	check(t, w.clk.AwaitDueFrom(t.Context(), hookDeadline, "(*server).handle"))
	w.clk.Advance(hookDeadline)
	got := <-answered
	if got[1] != `{"done":{"exit":0}}` {
		t.Fatalf("SessionStart answered %q then %q", got[0], got[1])
	}
	text := contextOf(t, got[0])
	for _, want := range []string{proto.FrameText, "team alpha: you are ", "Deliveries arrive in this conversation by themselves."} {
		if !strings.Contains(text, want) {
			t.Errorf("frame %q lacks %q", text, want)
		}
	}
	if log := w.log.String(); !strings.Contains(log, "deadline of 300ms passed") || strings.Contains(log, "context canceled") {
		t.Errorf("link.log does not name the deadline: %q", log)
	}
	release()
	until(t, l.eng.Live)
}
