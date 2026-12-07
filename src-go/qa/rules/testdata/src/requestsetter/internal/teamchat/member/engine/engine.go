// Package engine stands for teamchat's engine: the setters that change the state its delivery
// loop and status read, each a turn on its state goroutine bounded by the caller's context.
package engine

import "context"

// SessionFacts are the session's socket, token and transcript.
type SessionFacts struct{ Socket, Token, Transcript string }

// Unusable is the hook-stdin count.
type Unusable struct{ HookStdin int64 }

// HookView is what a hook answers from.
type HookView struct{ Live bool }

// Engine is the link's engine.
type Engine struct{ ops chan func() }

func (e *Engine) do(ctx context.Context, f func()) error {
	select {
	case e.ops <- f:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SetSession is a delivery-state setter.
func (e *Engine) SetSession(ctx context.Context, _ SessionFacts) error {
	return e.do(ctx, func() {})
}

// SetUnusable is a status-state setter.
func (e *Engine) SetUnusable(ctx context.Context, _ Unusable) error {
	return e.do(ctx, func() {})
}

// HookView is a read, not a setter.
func (e *Engine) HookView(ctx context.Context) (HookView, error) {
	return HookView{}, e.do(ctx, func() {})
}

// SetHealth takes no context: nothing bounds it.
func (e *Engine) SetHealth(_ bool) {}

// Own calls a setter inside the engine itself, which owns them: not flagged.
func (e *Engine) Own(ctx context.Context) {
	if err := e.SetSession(ctx, SessionFacts{}); err != nil {
		return
	}
}
