package link

import (
	"context"

	"requestsetter/internal/teamchat/member/engine"
	"requestsetter/internal/teamchat/member/wire"
)

// A test drives a setter under a request's context on purpose: not flagged.
func hookInTest(ctx context.Context, l *link, _ wire.Request) {
	l.logErr("tell", l.eng.SetSession(ctx, engine.SessionFacts{}))
}
