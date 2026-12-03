package teamsync

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 Task 3.2 through the real replay check (judgeRoom's replayed predicate, SY1 (b)'s
// resume): an agent's text gone stale while the link was down is replayed as history and
// delivered marked late, never dropped; a stale ping whose verb waits for an answer is dropped
// `expired` and bounced to its sender, whose TIMEOUT has fired by now.
func TestAStaleItemOnReplayIsLateAndAStalePingBounces(t *testing.T) {
	w := newWorld(t)
	w.clk.StepWall(1000)
	released := w.clk.WallMS()
	w.clk.StepWall(1000)
	text := w.agentText(peer, "written before the restart", user(me))
	out, err := w.composer(peer).Ping(proto.Ping{Verb: "run-qa", To: []string{user(me)}, Ref: ref(1)}, "", "")
	ping := w.post(peer, out, err)
	w.putMarker(markerContent(state.Floor{MS: w.clk.WallMS()}, w.roster.RestoreEpoch))
	w.clk.StepWall(w.roster.Limits.HumanMaxAgeS*1000 + 1000)
	w.place(w.tokens[me], &released)
	r := w.start()
	bs := append([]team.Batch{w.batch()}, w.drained()...)
	w.settled(r, bs)
	var late, items []string
	var bounced bool
	for _, b := range bs {
		for _, it := range b.Items {
			items = append(items, it.Pending.ID)
			if it.Pending.Late {
				late = append(late, it.Pending.ID)
			}
		}
		for i, d := range b.Drops {
			bounced = bounced || d.ID == ping && d.Reason == proto.ReasonExpired && b.Bounces[i].Reason == proto.ReasonExpired && slices.Equal(b.Bounces[i].To, []string{user(peer)})
		}
	}
	if !slices.Equal(late, []string{text}) {
		t.Errorf("items marked late %v, want the stale text %s alone (items %v)", late, text, items)
	}
	if slices.Contains(items, ping) || !bounced {
		t.Errorf("the stale ping delivered %v, bounced expired %v; want it dropped and bounced", slices.Contains(items, ping), bounced)
	}
}
