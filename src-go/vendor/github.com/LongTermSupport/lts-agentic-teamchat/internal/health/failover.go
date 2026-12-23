package health

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
// the tick's period, the runs file's path, its guard and the sink its causes go to are given
// together or not at all.
func (c Config) failoverConfigured() (bool, error) {
	given := []bool{c.Failover != nil, c.Boot != nil, c.Period > 0, c.FailoverPath != nil, c.FailoverGuard != nil, c.Diag != nil}
	n := 0
	for _, g := range given {
		if g {
			n++
		}
	}
	if n != 0 && n != len(given) {
		return false, errors.New("health: the failover seam, the boot clock, the period, the runs file's path, the guard and the diagnostic sink are given together")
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

// unusableStandby is the problem of a declared standby that could not take over now, so that a team
// is not left believing it is covered (Plan 00002 Task 4.4): it is not an enrolled seat, or it has
// no fresh kit announce. A standby that is already acting is not asked.
func unusableStandby(standby *StandbyFacts, announced []string) []status.Problem {
	switch {
	case standby.Acting == standby.Standby:
		return nil
	case standby.StandbyGone:
		return []status.Problem{{
			What: "the declared standby is not an enrolled seat, so it cannot be promoted",
			Fix:  "enrol the standby seat again, or declare another standby",
		}}
	case !slices.Contains(announced, standby.Standby):
		return []status.Problem{{
			What: "the declared standby has no fresh kit announce, so it will not be promoted",
			Fix:  "start the standby seat on a kit that posts an announce; it posts one soon after it starts",
		}}
	}
	return nil
}

// problemWithCause is one failover problem under its own words. A problem names its cause as a fixed
// class and never carries an error's own text: the cause goes to the diagnostic sink, and a sink that
// cannot be written adds a problem of its own.
func (t *Tick) problemWithCause(team Team, what, fix string, cause error) []status.Problem {
	problems := []status.Problem{{What: what, Fix: fix}}
	if cause == nil {
		return problems
	}
	if err := t.cfg.Diag(team.ID, what, cause); err != nil {
		problems = append(problems, status.Problem{
			What: "the tick's diagnostic output cannot be written, so the cause of a failover step is lost",
			Fix:  "check that the admin binary's standard error is writable",
		})
	}
	return problems
}

// failoverStep is the coordinator switch decision for one tick, taken under the team lock: the
// problems it adds to the team's record. It decides nothing without a view, with a restore
// recorded, or for a team that declares no standby, and it keeps no runs then either.
func (t *Tick) failoverStep(ctx context.Context, team Team, f *facts) []status.Problem {
	standby := f.view.Standby
	if !t.failoverOn || f.viewFailed || f.restore != nil || standby == nil {
		return nil
	}
	// A resting team gets no switch (Plan 00002 Task 0.3, DESIGN.md OQ5) and keeps its runs as they
	// were, so the readings start again once someone posts; a switch the roster records is half
	// made and is still finished.
	if standby.Resting && standby.Pending.Promote == "" {
		return nil
	}
	path := t.cfg.FailoverPath(team.ID)
	// A restore, a carry or a drill import under way makes no switch, and a guard that cannot tell
	// is the same: the runs are kept as they were. The problem says both causes, the sink which.
	if err := t.cfg.FailoverGuard(team.ID); err != nil {
		return t.problemWithCause(team, "the coordinator switch is held while a restore, a carry or a drill import is recorded, or the guard could not tell whether one is",
			"finish or remove a record, or see the tick's diagnostic output for what the guard could not read; the switch is decided again at the next tick", err)
	}
	// A start time that cannot be read would be stored as zero, and a restart of the homeserver would
	// not show against it (Plan 00002 Task 4.8): the step decides nothing and says so.
	if f.unit.ActiveSince.IsZero() {
		return t.problemWithCause(team, "the homeserver's start time cannot be read, so a restart of it would not be seen", "check that the homeserver's unit state can be read", nil)
	}
	prev, found, err := failover.Load(path)
	if err != nil {
		return t.problemWithCause(team, "the failover record cannot be read", "inspect the team's failover.json in the status directory, and remove it once it is understood", err)
	}
	bootID, bootMS, err := t.cfg.Boot()
	if err != nil {
		return t.problemWithCause(team, "the failover step cannot read the boot clock", "check that the host's boot id and boot clock can be read", err)
	}
	now := failover.Stamp{BootID: bootID, BootMS: bootMS, HomeserverSinceMS: f.unit.ActiveSince.UnixMilli()}
	reading := failover.Reading{
		Primary: readingOf(f.view.Presence, standby.Primary), Standby: readingOf(f.view.Presence, standby.Standby),
		Break: !found || failover.Broken(prev.Stamp, now, t.cfg.Period),
	}
	facts := failover.Facts{
		Declared: failover.Declared{Primary: standby.Primary, Standby: standby.Standby}, Acting: standby.Acting, Returning: standby.Returning,
		Primary: failover.Seat{Handle: standby.Primary, Gone: standby.PrimaryGone},
		// A standby with no fresh kit announce is not promoted (Plan 00002 Task 1.6a): its kit may
		// predate the key, or it may have restarted onto one that posts none. The primary's kit is
		// not asked, because handing back is to the declared coordinator whatever it runs.
		Standby: failover.Seat{Handle: standby.Standby, Gone: standby.StandbyGone, OldKit: !slices.Contains(f.view.Announced, standby.Standby)},
	}
	if standby.Pending.Promote != "" {
		recorded := standby.Pending
		facts.Pending = &recorded
	}
	decision, next := failover.Decide(facts, prev.State, reading)
	problems := unusableStandby(standby, f.view.Announced)
	if failover.Uncovered(facts, next) {
		problems = append(problems, status.Problem{
			What: "the acting coordinator is absent and the declared standby cannot take over",
			Fix:  "restart the acting coordinator's seat, or make the declared standby usable (see the standby problem beside this one)",
		})
	}
	if decision.Kind != failover.KindNone {
		if err := t.cfg.Failover.Apply(ctx, team.ID, decision); err != nil {
			// The runs are kept as they were, so the next tick decides the same again.
			return t.problemWithCause(team, "the coordinator switch could not be made", "see the tick's diagnostic output for the cause", err)
		}
	}
	if decision.Damped && standby.Acting == standby.Standby {
		problems = append(problems, status.Problem{
			What: "the coordinator hand-back is damped",
			Fix:  fmt.Sprintf("the primary returns after %d present readings; it flapped, and its seat should be checked", failover.DampedHandBackAfter),
		})
	}
	if err := failover.Save(path, failover.Saved{State: next, Stamp: now}, t.cfg.GID); err != nil {
		return append(problems, t.problemWithCause(team, "the failover record cannot be written", "check the status directory is writable and has space", err)...)
	}
	return problems
}
