package link

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/hooktext"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// cancelFresh is how long after it was given a withdrawal is still told.
const cancelFresh = 10 * time.Minute

// queueSignal takes the operator's signal the keeper read from the control directory (Plan
// 00265 R87) and tells the queue's signals in the keeper's order, one goroutine at a time, so
// a withdrawal never overtakes the warning it withdraws.
func (l *link) queueSignal(ctx context.Context, s state.OperatorSignal) {
	l.signalMu.Lock()
	defer l.signalMu.Unlock()
	l.signals = append(l.signals, s)
	if l.draining {
		return
	}
	l.draining = true
	l.bg.Go(func() { l.drainSignals(ctx) })
}

func (l *link) drainSignals(ctx context.Context) {
	for {
		l.signalMu.Lock()
		if len(l.signals) == 0 {
			l.draining = false
			l.signalMu.Unlock()
			return
		}
		s := l.signals[0]
		l.signals = l.signals[1:]
		l.signalMu.Unlock()
		l.signal(ctx, s)
	}
}

// notice is s as the session is told it now: a warning with the minutes left (at least 1),
// and false for a warning whose minutes have run out or a withdrawal past cancelFresh.
func (l *link) notice(s state.OperatorSignal) (proto.OperatorSignal, bool) {
	now := l.cfg.Clock.WallMS()
	if s.Kind == state.SignalRebootCancelled {
		return proto.OperatorSignal{Kind: s.Kind}, now < s.AtMS+cancelFresh.Milliseconds()
	}
	end := s.AtMS + (time.Duration(s.Minutes) * time.Minute).Milliseconds()
	if now >= end {
		return proto.OperatorSignal{}, false
	}
	left := int((time.Duration(end-now)*time.Millisecond + time.Minute - 1) / time.Minute)
	return proto.OperatorSignal{Kind: s.Kind, Minutes: min(left, s.Minutes)}, true
}

// signal tells one signal on the inbox socket in the delivery loop's turn, as MEMBERSHIP is: a
// local fact from the owner on the host, never sent over the homeserver. One the socket did not
// take is owed to the next prompt; one told replaces any owed before it; one that cannot render
// never can, so it is logged and dropped.
func (l *link) signal(ctx context.Context, s state.OperatorSignal) {
	sig, current := l.notice(s)
	if !current {
		l.logf("link: the operator signal %s (%s) is past its time; not told", s.ID, s.Kind)
		return
	}
	written, err := l.eng.SendSignal(ctx, sig)
	if se, ok := errors.AsType[*proto.SlotError](err); ok {
		l.logf("link: the operator signal %s cannot be told (%v); dropped", s.ID, se)
		return
	}
	if err != nil || !written {
		l.logErr("send the operator signal", err)
		l.owedSignal.Store(&s)
		return
	}
	l.owedSignal.Store(nil)
	l.logf("link: the operator signal %s (%s) delivered", s.ID, s.Kind)
}

// owedSignalLines is the prompt's signal: the one the socket did not take, with the minutes
// left now, rendered with a fresh nonce, said once; none once its time has passed.
func (l *link) owedSignalLines() []string {
	s := l.owedSignal.Swap(nil)
	if s == nil {
		return nil
	}
	sig, current := l.notice(*s)
	if !current {
		return nil
	}
	nonce, err := newNonce()
	if err == nil {
		var text string
		text, err = sig.Render(nonce)
		if err == nil {
			return []string{hooktext.Membership(strings.Split(text, "\n"))}
		}
	}
	l.logErr("render the owed operator signal", err)
	return nil
}
