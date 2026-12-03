package teamsync

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 Task 5.3 (C7): the team remembers the kit level each agent sender was last judged
// with, in memory, for the roster view; a sender never seen with one has no entry, and a copy is
// given, never the team's own map.
func TestKitsSeenAreRemembered(t *testing.T) {
	w := newWorld(t)
	r := w.start()
	w.batch()
	r.poll(t)
	if kits := r.tm.Notices().Kits(); len(kits) != 0 {
		t.Fatalf("kits before any send: %v", kits)
	}
	w.agentText(peer, "hello", user(me))
	w.batch()
	r.poll(t)
	kits := r.tm.Notices().Kits()
	if kits[user(peer)] != proto.KitLevel || len(kits) != 1 {
		t.Fatalf("kits %v, want peer's %d alone", kits, proto.KitLevel)
	}
	kits[user(coord)] = 7
	if _, ok := r.tm.Notices().Kits()[user(coord)]; ok {
		t.Error("a caller's change reached the team's kits")
	}
}
