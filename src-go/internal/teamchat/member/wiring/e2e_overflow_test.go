package wiring

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// agentShare is pending's room for agent items: its cap less the HUMAN and TIMEOUT reserve.
const agentShare = 2048 - 256

// storePath is alpha's store in the world's state root.
func (w *world) storePath() string { return w.state + "/" + teamName + "/store.json" }

// store is alpha's store as it is on disk.
func (w *world) store() state.Store {
	w.t.Helper()
	data, err := os.ReadFile(w.storePath())
	check(w.t, err)
	var st state.Store
	check(w.t, json.Unmarshal(data, &st))
	return st
}

// fillAgentShare writes alpha's store back with pending's agent share full: agent items held
// by the budget an hour ahead, so none is delivered while the test runs.
func (w *world) fillAgentShare() {
	w.t.Helper()
	st := w.store()
	agents := 0
	for _, p := range st.Pending {
		if p.Item != records.KindHuman && p.Item != records.KindTimeout {
			agents++
		}
	}
	from, sent := w.user(peer), st.Run.StartedMS
	for i := 0; agents < agentShare; i++ {
		st.Pending = append(st.Pending, state.Pending{
			ID: fmt.Sprintf("$%043d", i), Room: proto.PurposeMain, Item: records.KindPeer, SentMS: sent, From: from,
			NotBefore: sent + proto.HoldHorizonMs, HeldWhy: proto.ReasonBudget,
		})
		agents++
	}
	data, err := json.Marshal(st)
	check(w.t, err)
	w.replace(w.storePath(), data)
}

// Plan 00267 C4: teamsync's overflow reaches the store write. With
// pending's agent share full on disk, a peer's item is dropped for rate in the ledger and its
// bounce queued or posted, through the real judge and the real store write, and the sync goes
// on: a human's item after it is still delivered.
func TestE2EAFullAgentShareDropsAPeerItemForRate(t *testing.T) {
	w := newWorld(t, fakeServer(t))
	first := w.seated()
	first.cleanup()
	w.fillAgentShare()
	s := w.seated()
	fromPeer := w.peerText("past a full share")
	human := w.say("after the overflow")
	var drops []state.Drop
	eventually(t, func() bool {
		drops = w.store().Drops
		return slices.ContainsFunc(drops, func(d state.Drop) bool {
			return d.ID == fromPeer && d.Reason == proto.ReasonRate && d.Bounce != state.BounceNone
		})
	}, func() string { return fmt.Sprintf("drops %+v: %s", drops, s.describe()) })
	// The sync went on past the overflow: the human's later item is owed (the reserve holds it)
	// or delivered. It is read from the store, not through recv, whose deadline a store this
	// large can outrun under -race.
	eventually(t, func() bool {
		st := w.store()
		return slices.ContainsFunc(st.Pending, func(p state.Pending) bool { return p.ID == human }) ||
			slices.ContainsFunc(st.Ledger, func(l state.Ledger) bool { return l.ID == human })
	}, s.describe)
	if slices.ContainsFunc(w.store().Pending, func(p state.Pending) bool { return p.ID == fromPeer }) {
		t.Fatalf("the overflowed item is pending too: %s", s.describe())
	}
}
