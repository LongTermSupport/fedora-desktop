package link

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/engine"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
)

// Issue 73: the slot keeps the latest facts, numbered in the order told; a field a later fact
// leaves empty keeps the earlier one's (the token a SessionStart told is not lost to a prompt
// that carried none), idle is always the latest, and taking the slot empties it.
func TestTheOwedSlotKeepsTheLatestFacts(t *testing.T) {
	var o owed
	o.wake = make(chan struct{}, 1)
	first := o.session(engine.SessionFacts{Socket: "/a.sock", Token: "t1", Transcript: "/a.jsonl", Idle: true})
	second := o.session(engine.SessionFacts{Socket: "/b.sock", Idle: false})
	if first.Seq != 1 || second.Seq != 2 {
		t.Fatalf("numbered %d then %d", first.Seq, second.Seq)
	}
	want := engine.SessionFacts{Socket: "/b.sock", Token: "t1", Transcript: "/a.jsonl", Idle: false, Seq: 2}
	if second != want {
		t.Fatalf("merged %+v, want %+v", second, want)
	}
	o.unusableCounts(state.Unusable{HookStdin: 1})
	o.unusableCounts(state.Unusable{HookStdin: 2})
	facts, u := o.take()
	if facts == nil || *facts != want || u == nil || u.HookStdin != 2 {
		t.Fatalf("taken %+v, %+v", facts, u)
	}
	if facts, u := o.take(); facts != nil || u != nil {
		t.Fatalf("taken again %+v, %+v", facts, u)
	}
	third := o.session(engine.SessionFacts{Idle: true})
	if third.Seq != 3 || third.Socket != "" {
		t.Fatalf("after a take %+v", third)
	}
	select {
	case <-o.wake:
	default:
		t.Fatal("no wake owed")
	}
}
