// Package link stands for teamchat's link: the hook requests, served under their deadline, and
// the keeper's messages, served on the link's run context.
package link

import (
	"context"
	"errors"
	"log"
	"time"

	"requestsetter/internal/teamchat/member/engine"
	"requestsetter/internal/teamchat/member/wire"
)

type link struct{ eng *engine.Engine }

func (l *link) logErr(what string, err error) {
	if err != nil {
		log.Printf("%s: %v", what, err)
	}
}

// serveHook is a request handler: its ctx ends at the request's deadline.
func (l *link) serveHook(ctx context.Context, req wire.Request) {
	l.answerHook(ctx, req.Op)
	if err := l.eng.SetUnusable(ctx, engine.Unusable{HookStdin: 1}); err != nil { // want `project_request_setter_logged`
		log.Print(err)
	}
	// A read is not a setter: its failure is answered by the hook's own fallback.
	if _, err := l.eng.HookView(ctx); err != nil {
		log.Print(err)
	}
	// A context of its own is not the request's.
	l.logErr("background", l.eng.SetSession(context.Background(), engine.SessionFacts{}))
	l.inClosure(ctx)
	l.derived(ctx)
}

// answerHook is the originating defect, one call down: the request's ctx handed on.
func (l *link) answerHook(ctx context.Context, op string) {
	l.tellSession(ctx, op)
}

// tellSession is issue 73's defect: the session's facts set once under the hook's 300 ms and
// the failure only logged.
func (l *link) tellSession(ctx context.Context, op string) {
	l.logErr("tell the engine the session", l.eng.SetSession(ctx, engine.SessionFacts{Socket: op})) // want `project_request_setter_logged`
	_ = l.eng.SetSession(ctx, engine.SessionFacts{})                                                // want `project_request_setter_logged`
}

// inClosure loses it inside a function literal.
func (l *link) inClosure(ctx context.Context) {
	func() {
		l.logErr("tell", l.eng.SetSession(ctx, engine.SessionFacts{})) // want `project_request_setter_logged`
	}()
}

// derived bounds the request's context tighter; it is still the request's.
func (l *link) derived(ctx context.Context) {
	bound, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	err := l.eng.SetSession(bound, engine.SessionFacts{}) // want `project_request_setter_logged`
	if err != nil {
		log.Print(err)
	}
}

// serveReturned answers the request with the setter's failure: the client sees it, not flagged.
func (l *link) serveReturned(ctx context.Context, _ wire.Request) error {
	if err := l.eng.SetSession(ctx, engine.SessionFacts{}); err != nil {
		return errors.Join(errors.New("tell the engine"), err)
	}
	return nil
}

// dispatch is a keeper message on the link's run context, which ends only with the link: its
// failure means the link is ending, so a log line is enough. Not flagged.
func (l *link) dispatch(ctx context.Context) {
	l.logErr("tell the engine the session", l.eng.SetSession(ctx, engine.SessionFacts{}))
}

// run is the link's life.
func (l *link) run(ctx context.Context) error {
	l.dispatch(ctx)
	l.serveHook(ctx, wire.Request{})
	return l.serveReturned(ctx, wire.Request{})
}
