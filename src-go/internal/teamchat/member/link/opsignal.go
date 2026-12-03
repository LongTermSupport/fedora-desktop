package link

import (
	"context"
	"errors"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/hooktext"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// signal is the operator's signal the keeper read from the control directory (Plan 00265
// R87), told on the inbox socket in the delivery loop's turn as MEMBERSHIP is. It is a local
// fact from the owner on the host, never sent over the homeserver. One the socket did not take
// is owed to the next prompt; one that cannot render never can, so it is logged and dropped.
func (l *link) signal(ctx context.Context, s state.OperatorSignal) {
	sig := proto.OperatorSignal{Kind: s.Kind, Minutes: s.Minutes}
	written, err := l.eng.SendSignal(ctx, sig)
	if se, ok := errors.AsType[*proto.SlotError](err); ok {
		l.logf("link: the operator signal %s cannot be told (%v); dropped", s.ID, se)
		return
	}
	if err != nil || !written {
		l.logErr("send the operator signal", err)
		l.owedSignal.Store(&sig)
		return
	}
	l.owedSignal.Store(nil)
	l.logf("link: the operator signal %s (%s) delivered", s.ID, s.Kind)
}

// owedSignalLines is the prompt's signal: the one the socket did not take, rendered with a
// fresh nonce, said once.
func (l *link) owedSignalLines() []string {
	sig := l.owedSignal.Swap(nil)
	if sig == nil {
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
