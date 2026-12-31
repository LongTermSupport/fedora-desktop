package health

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// Mirror writes the roster mirror into a team's mail rooms (Plan 00024). The mail channel's reader
// and sender cannot read the roster in the main room, so they judge whom to believe by the mirror
// in their own room and refuse it once it is older than a bound; the health tick rewrites it every
// time it runs, which is that bound's heartbeat. Beat is called with the team lock held, so it must
// not take it again, and it writes nothing for a team that declares no channel.
type Mirror interface {
	Beat(ctx context.Context, team paths.TeamID) error
}

// mirrorStep beats the mirror for the team. It runs after the failover step, so a switch made in
// this tick has its mirror written in the same one, and not while a restore is recorded, which is
// replacing the homeserver's data. A failed beat is a problem naming a fixed class, never the
// error's own text, and the tick goes on: stale is refused by the readers, the safe side, and the
// next tick tries again.
func (t *Tick) mirrorStep(ctx context.Context, team Team, f *facts) []status.Problem {
	if t.cfg.Mirror == nil || f.restore != nil {
		return nil
	}
	if err := t.cfg.Mirror.Beat(ctx, team.ID); err != nil {
		return []status.Problem{{
			What: "the roster mirror in the mail rooms was not written",
			Fix:  "the mail channel refuses mail until it is written; the next tick tries again, so if this stays, check the homeserver and run ccy-teams apply",
		}}
	}
	return nil
}
