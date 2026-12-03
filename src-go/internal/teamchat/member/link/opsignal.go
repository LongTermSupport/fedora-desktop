package link

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/hooktext"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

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
// and false for a warning whose minutes have run out, a withdrawal past state.CancelFresh, or
// a signal with no time.
func (l *link) notice(s state.OperatorSignal) (proto.OperatorSignal, bool) {
	now := l.cfg.Clock.WallMS()
	end, err := s.UntilMS()
	if err != nil {
		l.logErr("time the operator signal", err)
		return proto.OperatorSignal{}, false
	}
	if now >= end {
		return proto.OperatorSignal{}, false
	}
	if s.Kind == state.SignalRebootCancelled {
		return proto.OperatorSignal{Kind: s.Kind}, true
	}
	minute := time.Minute.Milliseconds()
	left := int((end - now + minute - 1) / minute)
	return proto.OperatorSignal{Kind: s.Kind, Minutes: min(left, s.Minutes)}, true
}

// signal tells one signal on the inbox socket in the delivery loop's turn, as MEMBERSHIP is: a
// local fact from the owner on the host, never sent over the homeserver. One the socket did not
// take is owed to the next prompt; one told, past its time or unrenderable replaces any owed
// before it (a later signal supersedes an earlier one); one that cannot render never can, so it
// is logged and dropped. The keeper is told the signal is taken only once the
// session has it or it can never be told, so one owed when this link ends reaches the next.
func (l *link) signal(ctx context.Context, s state.OperatorSignal) {
	sig, current := l.notice(s)
	if !current {
		l.logf("link: the operator signal %s (%s) is past its time; not told", s.ID, s.Kind)
		l.owedSignal.Store(nil)
		l.taken(s.ID)
		return
	}
	written, err := l.eng.SendSignal(ctx, sig)
	if se, ok := errors.AsType[*proto.SlotError](err); ok {
		l.logf("link: the operator signal %s cannot be told (%v); dropped", s.ID, se)
		l.owedSignal.Store(nil)
		l.taken(s.ID)
		return
	}
	if err != nil || !written {
		l.logErr("send the operator signal", err)
		l.owedSignal.Store(&s)
		return
	}
	l.owedSignal.Store(nil)
	l.logf("link: the operator signal %s (%s) delivered", s.ID, s.Kind)
	l.taken(s.ID)
}

// owedSignalLines is the prompt's signal: the one the socket did not take, with the minutes
// left now, rendered with a fresh nonce, said once; none once its time has passed.
func (l *link) owedSignalLines() []string {
	s := l.owedSignal.Swap(nil)
	if s == nil {
		return nil
	}
	defer l.taken(s.ID)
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

// taken tells the keeper this link is done with the signal id.
func (l *link) taken(id string) {
	l.send(wire.Msg{Kind: wire.KindTaken, Taken: &wire.Taken{ID: id}})
}
