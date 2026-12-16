package health

import (
	"context"
	"errors"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// Failover carries out what the failover decision says (Plan 00002). Apply is called with the
// team lock held, so it must not take it again, and it records a switch before it writes any
// part of it. A failed Apply is tried again at the next tick, with the same readings.
type Failover interface {
	Apply(ctx context.Context, team paths.TeamID, d failover.Decision) error
}

// BootClock is the host's boot: its identity, and the milliseconds the boot clock has run, which
// does not jump with the wall clock.
type BootClock func() (id string, ms int64, err error)

// failoverConfigured is whether the tick decides a coordinator switch: the seam, the boot clock,
// the tick's period and the runs file's path are given together or not at all.
func (c Config) failoverConfigured() (bool, error) {
	given := []bool{c.Failover != nil, c.Boot != nil, c.Period > 0, c.FailoverPath != nil}
	n := 0
	for _, g := range given {
		if g {
			n++
		}
	}
	if n != 0 && n != len(given) {
		return false, errors.New("health: the failover seam, the boot clock, the period and the runs file's path are given together")
	}
	return n != 0, nil
}

// readingOf is a seat's presence as one reading: unavailable is an idle seat, not a present one;
// a seat the view does not name is unknown.
func readingOf(presence map[string]string, handle string) failover.Presence {
	switch presence[handle] {
	case "online":
		return failover.Online
	case "unavailable", "offline":
		return failover.NotOnline
	}
	return failover.Unknown
}

// failoverStep is the coordinator switch decision for one tick, taken under the team lock: the
// problems it adds to the team's record. It decides nothing without a view, with a restore
// recorded, or for a team that declares no standby, and it keeps no runs then either.
func (t *Tick) failoverStep(ctx context.Context, team Team, f *facts) []status.Problem {
	standby := f.view.Standby
	if !t.failoverOn || f.viewFailed || f.restore != nil || standby == nil {
		return nil
	}
	path := t.cfg.FailoverPath(team.ID)
	// A problem names its cause as a fixed class and never carries an error's own text.
	bad := func(what, fix string) []status.Problem {
		return []status.Problem{{What: what, Fix: fix}}
	}
	prev, found, err := failover.Load(path)
	if err != nil {
		return bad("the failover record cannot be read", "inspect the team's failover.json in the status directory, and remove it once it is understood")
	}
	bootID, bootMS, err := t.cfg.Boot()
	if err != nil {
		return bad("the failover step cannot read the boot clock", "check that the host's boot id and boot clock can be read")
	}
	now := failover.Stamp{BootID: bootID, BootMS: bootMS}
	if !f.unit.ActiveSince.IsZero() {
		now.HomeserverSinceMS = f.unit.ActiveSince.UnixMilli()
	}
	reading := failover.Reading{
		Primary: readingOf(f.view.Presence, standby.Primary), Standby: readingOf(f.view.Presence, standby.Standby),
		Break: !found || failover.Broken(prev.Stamp, now, t.cfg.Period),
	}
	facts := failover.Facts{
		Declared: failover.Declared{Primary: standby.Primary, Standby: standby.Standby}, Acting: standby.Acting,
		Primary: failover.Seat{Handle: standby.Primary, Gone: standby.PrimaryGone},
		Standby: failover.Seat{Handle: standby.Standby, Gone: standby.StandbyGone},
	}
	decision, next := failover.Decide(facts, prev.State, reading)
	var problems []status.Problem
	if decision.Kind != failover.KindNone {
		if err := t.cfg.Failover.Apply(ctx, team.ID, decision); err != nil {
			// The runs are kept as they were, so the next tick decides the same again.
			return bad("the coordinator switch could not be made", "see the health tick's log for the cause")
		}
	}
	if decision.Damped && standby.Acting == standby.Standby {
		problems = append(problems, status.Problem{
			What: "the coordinator hand-back is damped",
			Fix:  fmt.Sprintf("the primary returns after %d present readings; it flapped, and its seat should be checked", failover.DampedHandBackAfter),
		})
	}
	if err := failover.Save(path, failover.Saved{State: next, Stamp: now}, t.cfg.GID); err != nil {
		return append(problems, bad("the failover record cannot be written", "check the status directory is writable and has space")...)
	}
	return problems
}
