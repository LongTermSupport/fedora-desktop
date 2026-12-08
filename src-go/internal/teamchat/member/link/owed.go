package link

import (
	"context"
	"sync"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/engine"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
)

// owed is what the link owes the engine and hands it off any request's deadline (issue 73): the
// latest session facts and unusable counts not yet taken, which applyOwed gives the engine on
// the link's run context, waiting as long as the state goroutine is busy. A hook only fills the
// slot, so its answer never waits for the engine and a busy engine loses nothing.
type owed struct {
	mu       sync.Mutex
	seq      int64
	facts    *engine.SessionFacts
	unusable *state.Unusable
	wake     chan struct{}
}

// session owes f, numbered after every fact owed before it; a field f leaves empty keeps the
// value of facts owed and not yet taken. It is the facts now owed.
func (o *owed) session(f engine.SessionFacts) engine.SessionFacts {
	o.mu.Lock()
	o.seq++
	f.Seq = o.seq
	if old := o.facts; old != nil {
		f.Socket = cmpOr(f.Socket, old.Socket)
		f.Token = cmpOr(f.Token, old.Token)
		f.Transcript = cmpOr(f.Transcript, old.Transcript)
	}
	o.facts = &f
	o.mu.Unlock()
	o.poke()
	return f
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// unusableCounts owes u, which replaces any counts owed: they are session.json's, so the latest
// holds every earlier one.
func (o *owed) unusableCounts(u state.Unusable) {
	o.mu.Lock()
	o.unusable = &u
	o.mu.Unlock()
	o.poke()
}

func (o *owed) poke() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// take empties the slot: the facts and counts owed, nil for none.
func (o *owed) take() (*engine.SessionFacts, *state.Unusable) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, u := o.facts, o.unusable
	o.facts, o.unusable = nil, nil
	return f, u
}

// oweSession owes the engine the session's facts, and is them, numbered.
func (l *link) oweSession(f engine.SessionFacts) engine.SessionFacts { return l.debt.session(f) }

// oweUnusable owes the engine the unusable counts.
func (l *link) oweUnusable(u state.Unusable) { l.debt.unusableCounts(u) }

// applyOwed gives the engine what is owed each time something is, until the link ends: on the
// run context, so a call waits for a busy state goroutine and fails only when the link is
// ending. Facts a hook's view already gave are given again; the engine keeps the newest by
// number.
func (l *link) applyOwed(ctx context.Context) {
	for {
		select {
		case <-l.quit:
			return
		case <-ctx.Done():
			return
		case <-l.debt.wake:
		}
		facts, unusable := l.debt.take()
		if facts != nil {
			if err := l.eng.SetSession(ctx, *facts); err != nil {
				l.logf("link: the session's facts are not given the engine, the link is ending: %v", err)
				return
			}
		}
		if unusable != nil {
			if err := l.eng.SetUnusable(ctx, *unusable); err != nil {
				l.logf("link: the unusable counts are not given the engine, the link is ending: %v", err)
				return
			}
		}
	}
}
