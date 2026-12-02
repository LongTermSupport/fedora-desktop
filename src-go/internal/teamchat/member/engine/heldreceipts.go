package engine

import (
	"errors"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// heldAfterMS is how long an agent item waits unproven before its sender is told it is held
// (Plan 00267 C2's N minutes).
const heldAfterMS = int64(5 * 60 * 1000)

// heldOwed is the `held` receipt each pending item of s owes at nowMS (Plan 00267 Task 4.1b): an
// item that owes a delivered receipt at its proof, sent heldAfterMS ago or more and not handed,
// whose reason to wait (heldWhy) differs from the one sent holds for it. Each is noted in sent;
// sent forgets an item no longer pending.
func heldOwed(s *state.Store, sent map[string]string, live bool, nowMS int64) []state.Outgoing {
	var out []state.Outgoing
	pending := map[string]bool{}
	for _, p := range s.Pending {
		pending[p.ID] = true
		why := heldWhy(p, live, nowMS)
		if why == "" || sent[p.ID] == why || nowMS-p.SentMS < heldAfterMS {
			continue
		}
		o, owed := s.Delivered(p, nowMS)
		if !owed {
			continue
		}
		o.State, o.Reason = proto.ReceiptHeld, why
		sent[p.ID] = why
		out = append(out, o)
	}
	for id := range sent {
		if !pending[id] {
			delete(sent, id)
		}
	}
	return out
}

// heldWhy is why pending item p waits at nowMS, "" when it is in flight or waits for nothing but
// a live delivery's turn: its forge recheck, its limit's time, missing from the transcript, or a
// delivery that is not live (absent).
func heldWhy(p state.Pending, live bool, nowMS int64) string {
	switch {
	case p.Handed != nil:
		return ""
	case p.ForgeHeld(), p.HeldWhy != "" && p.NotBefore > nowMS:
		return p.HeldWhy
	case p.Held:
		return proto.ReasonMissing
	case !live:
		return proto.ReasonAbsent
	}
	return ""
}

// heldPass queues the held receipts every held team's items owe now, outside the room kept for
// proofs and acks, on the state goroutine. A receipt the queue cannot hold is not noted as told,
// so a later pass tells it once there is room.
func (e *Engine) heldPass() {
	live, now := e.liveLocked(), e.cfg.Clock.WallMS()
	for _, id := range e.order() {
		h := e.teams[id]
		if h.store == nil || h.removed {
			continue
		}
		if h.heldSent == nil {
			h.heldSent = map[string]string{}
		}
		owed := heldOwed(h.store, h.heldSent, live, now)
		if len(owed) == 0 {
			continue
		}
		err := e.changeLocked(id, func(_ *held, s *state.Store) (bool, error) {
			queued := false
			for _, o := range owed {
				err := s.AddBounce(o)
				switch {
				case errors.Is(err, state.ErrFull):
					delete(h.heldSent, o.Of)
				case err != nil:
					return false, err
				default:
					queued = true
				}
			}
			return queued, nil
		})
		if err != nil {
			e.logf("team %s: held receipts not queued: %v", id, err)
			for _, o := range owed {
				delete(h.heldSent, o.Of)
			}
		}
	}
}
