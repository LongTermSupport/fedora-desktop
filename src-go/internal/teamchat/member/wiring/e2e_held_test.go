package wiring

import (
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Plan 00267 Task 6.2 end to end: delivered only on proof, and a session that is absent or
// restarting holds what is sent to it, then has it delivered. The sender is C, a --plain
// session, and the addressee K (me); C's `status <id>` is what C sees. Compaction (a transcript
// that shrinks or rotates under a delivery) is proven in process: engine
// TestATruncatedOrRotatedTranscript.

// statusOf is the sender session's receipt record of id for K.
func (s *session) statusOf(id string) map[string]any {
	s.w.t.Helper()
	for _, r := range s.records("status", id, "--team", teamName) {
		if r["kind"] == "receipt" && r["to"] == me {
			return r
		}
	}
	s.w.t.Fatalf("status %s has no receipt record for K: %s", id, s.describe())
	return nil
}

// The live success criterion, as far as a fake Claude Code goes: K's Claude Code session has
// not started (no SessionStart has told the link its inbox), so C's say is held `absent`, which
// C's status shows; once the session starts, the say is delivered into it and C's status shows
// it delivered.
func TestE2EAnAbsentSessionHoldsThenDelivers(t *testing.T) {
	k := newWorld(t, fakeServer(t))
	ks := k.claude(k.desiredFlags(state.InboundAccept)...)
	ks.seatedIn()
	cs := k.member(coord, coordSeat, "c").seated()
	said := cs.posted(new("said while your session is away\n"), "say", "--to", kShort, "--team", teamName)
	cs.awaitStatus(said, proto.ReceiptHeld, proto.ReasonAbsent)
	ks.startAnswered()
	cs.awaitStatus(said, proto.ReceiptDelivered, "")
}

// statusReads is how many times the socket-write row reads C's status after the write.
const statusReads = 20

// A socket write alone is never delivered: K's Claude Code takes the frame on its inbox but
// writes nothing of it to its transcript, so the link never finds its proof, and C's status
// never shows it delivered (it waits, unproven, for the missing clock, engine
// TestMissingAfter180sQuietSinceStop). Once the transcript records again, a second say is.
func TestE2EASocketWriteAloneIsNeverDelivered(t *testing.T) {
	k := newWorld(t, fakeServer(t))
	ks := k.claude(k.desiredFlags(state.InboundAccept)...)
	ccAsk[bool](ks, "deaf")
	ks.startAnswered()
	ks.seatedIn()
	cs := k.member(coord, coordSeat, "c").seated()
	unseen := cs.posted(new("written, never seen\n"), "say", "--to", kShort, "--team", teamName)
	eventually(t, func() bool { return len(userFrames(ks.frames())) == 1 }, ks.describe)
	for range statusReads {
		if r := cs.statusOf(unseen); r["state"] == proto.ReceiptDelivered {
			t.Fatalf("a socket write with no transcript line was delivered: %v", r)
		}
	}
	ccAsk[bool](ks, "hear")
	seen := cs.posted(new("written and seen\n"), "say", "--to", kShort, "--team", teamName)
	cs.awaitStatus(seen, proto.ReceiptDelivered, "")
	if r := cs.statusOf(unseen); r["state"] == proto.ReceiptDelivered {
		t.Fatalf("the unseen write was delivered with the seen one: %v", r)
	}
}

// A session restarting: K's keeper ends, C's say is posted while K has no link, and once K is
// back it receives the say and C's status shows it delivered. While K is down nothing can
// confirm it, so C sees no receipt yet (`none`), never a delivery.
func TestE2EARestartingSessionGetsItOnceBack(t *testing.T) {
	k, _, ks, cs := pair(t, fakeServer(t))
	kill(t, ks.keeper.Pid(), syscall.SIGTERM)
	ks.wait()
	said := cs.posted(new("said while you restart\n"), "say", "--to", kShort, "--team", teamName)
	if r := cs.statusOf(said); r["state"] != "none" {
		t.Fatalf("before K is back: %v", r)
	}
	k.seated().recvUntil(said)
	cs.awaitStatus(said, proto.ReceiptDelivered, "")
}
