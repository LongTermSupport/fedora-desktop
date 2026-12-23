package failover

// Decide is the tick's decision for one reading (DESIGN.md section 1's state table), and the state
// to save after it. It changes none of its inputs.
//
// A switch recorded and not finished is finished first, whatever the reading says. With no standby
// declared nothing is decided and the runs are dropped. Otherwise each seat's run is advanced by the
// reading, and the decision is made from the runs: only the acting seat's absence, the other's
// presence and the damper decide a switch.
func Decide(f Facts, s State, r Reading) (Decision, State) {
	if f.Pending != nil {
		return finish(f), s
	}
	if f.Declared.Standby == "" {
		return Decision{}, State{}
	}
	next, quiet := advance(s, r)
	damped := next.Handbacks >= DamperHandbacks
	d := Decision{Damped: damped}
	switch f.Acting {
	case f.Declared.Primary:
		d = decidePrimaryActs(f, next, d)
	case f.Declared.Standby:
		d = decideStandInActs(f, next, d)
	}
	next.Quiet = quiet
	if d.Kind == KindSwitch {
		return d, afterSwitch(d, next)
	}
	return d, next
}

// finish is the recorded switch carried out: as recorded, or, when its target is no longer eligible,
// with the primary promoted at once.
func finish(f Facts) Decision {
	p := *f.Pending
	if p.Promote == f.Declared.Standby && ineligible(f.Standby) {
		return Decision{Kind: KindFinish, Switch: Switch{Promote: f.Declared.Primary}, Reason: ReasonTargetIneligible}
	}
	return Decision{Kind: KindFinish, Switch: p}
}

// advance is the state after the reading, with its runs advanced, and the ticks since the last
// switch. The damper's hand-backs are forgotten once a window has passed without a switch.
func advance(s State, r Reading) (State, int) {
	quiet := s.Quiet + 1
	next := State{
		Primary:   step(s.Primary, r.Primary, r.Break),
		Standby:   step(s.Standby, r.Standby, r.Break),
		Handbacks: s.Handbacks,
	}
	if quiet >= DamperWindow {
		next.Handbacks = 0
	}
	return next, quiet
}

// step is a run after one reading: an unknown reading or a break ends it; an equal reading lengthens
// it, up to RunCap; a different one starts a new run.
func step(run Run, p Presence, broke bool) Run {
	if broke || (p != Online && p != NotOnline) {
		return Run{}
	}
	if run.Presence != p {
		return Run{Presence: p, Count: 1}
	}
	if run.Count < RunCap {
		run.Count++
	}
	return run
}

func ineligible(s Seat) bool { return s.Gone || s.OldKit }

// isAbsent is a seat parked or lost, or not online for AbsentAfter readings in a row.
func isAbsent(s Seat, run Run) bool {
	return s.Gone || (run.Presence == NotOnline && run.Count >= AbsentAfter)
}

// isPresent is a seat not parked or lost and online for PresentAfter readings in a row.
func isPresent(s Seat, run Run) bool {
	return !s.Gone && run.Presence == Online && run.Count >= PresentAfter
}

// decidePrimaryActs is the state table's first row: the primary acts, is absent, and an eligible
// standby is present. A returning marker left set while the primary acts is withdrawn.
func decidePrimaryActs(f Facts, next State, d Decision) Decision {
	if isAbsent(f.Primary, next.Primary) && !ineligible(f.Standby) && isPresent(f.Standby, next.Standby) {
		d.Kind, d.Reason = KindSwitch, ReasonPrimaryAbsent
		d.Switch = Switch{Demote: f.Declared.Primary, Promote: f.Declared.Standby}
		return d
	}
	if f.Returning {
		d.Kind = KindWithdrawReturning
	}
	return d
}

// decideStandInActs is the state table's other rows, for the stand-in acting: handed back at once when
// it is absent and the primary present; otherwise the returning marker is set when the primary is
// present, withdrawn when its run breaks, and the role is handed back once it has stayed present long
// enough (longer while the damper holds).
func decideStandInActs(f Facts, next State, d Decision) Decision {
	back := Switch{Demote: f.Declared.Standby, Promote: f.Declared.Primary}
	primaryHere := isPresent(f.Primary, next.Primary)
	switch {
	case isAbsent(f.Standby, next.Standby) && primaryHere:
		d.Kind, d.Switch, d.Reason = KindSwitch, back, ReasonStandInGone
	case f.Returning && !primaryHere:
		d.Kind = KindWithdrawReturning
	case f.Returning && next.Primary.Count >= handBackAfter(d.Damped):
		d.Kind, d.Switch, d.Reason = KindSwitch, back, ReasonPrimaryBack
	case !f.Returning && primaryHere:
		d.Kind = KindSetReturning
	}
	return d
}

func handBackAfter(damped bool) int {
	if damped {
		return DampedHandBackAfter
	}
	return HandBackAfter
}

// afterSwitch is the state to save once a switch is decided: fresh runs and a fresh window, and a
// hand-back counted for the damper, which a takeover is not.
func afterSwitch(d Decision, next State) State {
	out := State{Handbacks: next.Handbacks}
	if d.Reason == ReasonPrimaryBack || d.Reason == ReasonStandInGone {
		out.Handbacks++
	}
	return out
}
