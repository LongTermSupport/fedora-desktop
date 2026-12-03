package teamsync

import (
	"maps"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// noteKit remembers the kit level an agent's judged event carried (C7 of Plan 00267): the last
// one seen, so a member that upgrades or falls back shows its kit as it now sends. An event that
// carries none (an older kit, a human, an event that did not decode) changes nothing.
func (t *Team) noteKit(v proto.Verdict) {
	if v.Content.Kit <= 0 || v.Event.Sender == "" {
		return
	}
	switch v.Class {
	case proto.SenderCoordinator, proto.SenderWorker, proto.SenderProbe:
	case proto.SenderNone, proto.SenderAdmin, proto.SenderHuman:
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.kits == nil {
		t.kits = map[string]int64{}
	}
	t.kits[v.Event.Sender] = v.Content.Kit
}

// Kits is each agent sender's kit level as last judged; a copy.
func (n notices) Kits() map[string]int64 {
	n.t.mu.Lock()
	defer n.t.mu.Unlock()
	return maps.Clone(n.t.kits)
}
