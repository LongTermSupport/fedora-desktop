package engine

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
)

// Plan 00267 Task 5.1: status <event-id> asks the one team the id resolves to for that send's
// states; --all-open asks every held team, or the --team named; a team's failure is its own.
func TestStatusSentAsksTheTeams(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops, dev := tid(t, "ops"), tid(t, "dev")
	fo, fd := w.held(ops), w.held(dev)
	for _, x := range []struct {
		f  *fakeTeam
		ss []records.SendState
	}{
		{fo, []records.SendState{{Team: ops, ID: evID(1), To: "a", State: records.SendHeld}}},
		{fd, []records.SendState{{Team: dev, ID: evID(2), To: "b", State: records.SendAwaiting}, {Team: dev, ID: evID(2), To: "c", State: records.SendDelivered}}},
	} {
		x.f.mu.Lock()
		x.f.sendStates = x.ss
		x.f.mu.Unlock()
	}
	d, out := w.serve(t.Context(), wire.OpSendState, wire.SendStateArgs{AllOpen: true})
	if d != (wire.Done{}) || out.kinds() != "send-state,send-state,send-state" || out.flushes != 1 {
		t.Fatalf("--all-open = %+v %s", d, out.kinds())
	}
	id := evID(2)
	d, out = w.serve(t.Context(), wire.OpSendState, wire.SendStateArgs{Team: &dev, ID: &id})
	if d != (wire.Done{}) || out.kinds() != "send-state,send-state" {
		t.Fatalf("status %s = %+v %s", id, d, out.kinds())
	}
	fd.mu.Lock()
	asked := slices.Clone(fd.sendStatesOf)
	fd.mu.Unlock()
	if !slices.Equal(asked, []string{"", id}) {
		t.Errorf("dev was asked %q, want --all-open then %s", asked, id)
	}
	if d, out := w.serve(t.Context(), wire.OpSendState, wire.SendStateArgs{Team: &ops, AllOpen: true}); d != (wire.Done{}) || out.kinds() != "send-state" {
		t.Fatalf("--all-open --team ops = %+v %s", d, out.kinds())
	}
	// Two teams and no clue to the id's is a usage error, as are both forms or neither.
	for name, a := range map[string]wire.SendStateArgs{
		"unknown id": {ID: &id},
		"both":       {Team: &dev, ID: &id, AllOpen: true},
		"neither":    {Team: &dev},
	} {
		if d := w.done(wire.OpSendState, a); d.Exit != int(exits.ExitUsage) {
			t.Errorf("%s = %+v", name, d)
		}
	}
	fo.mu.Lock()
	fo.sendStatesErr = context.DeadlineExceeded
	fo.mu.Unlock()
	if d := w.done(wire.OpSendState, wire.SendStateArgs{AllOpen: true}); d.Error == nil || d.Error.Code != exits.CodeTimedOut {
		t.Fatalf("--all-open past a team's deadline = %+v", d)
	}
	other := tid(t, "qa")
	if d := w.done(wire.OpSendState, wire.SendStateArgs{Team: &other, AllOpen: true}); d.Exit != int(exits.ExitUsage) {
		t.Fatalf("--team of a team not held = %+v", d)
	}
}
