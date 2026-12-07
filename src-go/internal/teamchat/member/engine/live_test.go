package engine

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
)

// statusTeamRecord is the status op's team record of the world's first held team.
func (w *world) statusTeamRecord() records.Team {
	w.t.Helper()
	done, out := w.serve(w.t.Context(), wire.OpStatus, wire.TeamsArgs{})
	if done.Exit != 0 {
		w.t.Fatalf("status = %+v", done)
	}
	for _, r := range out.recs {
		if tr, ok := r.(records.Team); ok {
			return tr
		}
	}
	w.t.Fatalf("status has no team record: %s", out.kinds())
	return records.Team{}
}

// Issue 73: whether delivery is live shows in status.json and in status's team record, so a
// seat whose session facts never reached the engine is not shown healthy: false until the
// socket, token and transcript are told, then true.
func TestStatusShowsLive(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	if st := dw.status(); len(st.Teams) != 1 || st.Teams[0].Live {
		t.Fatalf("status.json before the session's facts: %+v", st.Teams)
	}
	if tr := dw.statusTeamRecord(); tr.Live {
		t.Fatalf("the team record before the session's facts: %+v", tr)
	}
	dw.facts(true)
	if st := dw.status(); !st.Teams[0].Live {
		t.Fatalf("status.json once live: %+v", st.Teams)
	}
	if tr := dw.statusTeamRecord(); !tr.Live || tr.Delivery != state.DeliverySocket {
		t.Fatalf("the team record once live: %+v", tr)
	}
}

// A wait session is never live: nothing is pushed to a socket.
func TestAWaitSessionIsNotLive(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	a := tid(t, "alpha")
	w.held(a)
	check(t, w.e.SetSession(t.Context(), SessionFacts{Socket: testSocket, Token: testToken, Transcript: "/t.jsonl"}))
	if st := w.status(); st.Teams[0].Live {
		t.Fatalf("status.json of a wait session: %+v", st.Teams)
	}
}

// The link's facts are numbered: facts older than the last taken are dropped, so a late
// retry of old facts never undoes newer ones; unnumbered facts (0) are always taken.
func TestOlderSessionFactsAreDropped(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Socket: "/new.sock", Seq: 2}))
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Socket: "/old.sock", Seq: 1}))
	var socket string
	dw.local(func() { socket = dw.e.sess.socket })
	if socket != "/new.sock" {
		t.Fatalf("socket %q after older facts", socket)
	}
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Socket: "/keeper.sock"}))
	dw.local(func() { socket = dw.e.sess.socket })
	if socket != "/keeper.sock" {
		t.Fatalf("socket %q after unnumbered facts", socket)
	}
}

// HookViewWith takes the hook's facts and answers the view they make, in one turn.
func TestHookViewWithTakesTheFacts(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	v, err := dw.e.HookViewWith(t.Context(), SessionFacts{Socket: testSocket, Token: testToken, Transcript: dw.transcript, Seq: 1})
	check(t, err)
	if !v.Live || len(v.Teams) != 1 {
		t.Fatalf("view %+v", v)
	}
}
