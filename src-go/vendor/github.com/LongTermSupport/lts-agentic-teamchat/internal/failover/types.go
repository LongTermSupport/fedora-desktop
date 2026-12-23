// Package failover is the coordinator switch decision of Plan 00002: one pure function of the
// team's declaration and roster facts, the saved presence runs and one reading, that says whether to
// switch the acting coordinator between the declared primary and its standby, set or withdraw the
// returning marker, or finish a switch already recorded. It reads no clock, no file and no network;
// the host health tick (Plan 00002 Task 1.5) supplies the facts and the reading and keeps the runs.
package failover

// Presence is one reading of a seat: online, not online, or unknown (the read failed, the account was
// not found, or the tick could not take the team's lock).
type Presence string

// The three readings.
const (
	Online    Presence = "online"
	NotOnline Presence = "not-online"
	Unknown   Presence = "unknown"
)

// The numbers of the rule, in readings and never in seconds (DESIGN.md section 1), in one place.
const (
	// AbsentAfter is how many consecutive not-online readings make a seat absent.
	AbsentAfter = 10
	// PresentAfter is how many consecutive online readings make a seat present.
	PresentAfter = 3
	// HandBackAfter is how many consecutive online readings the primary needs, while returning, to be
	// handed the role back.
	HandBackAfter = 10
	// DampedHandBackAfter is the same once the damper holds.
	DampedHandBackAfter = 60
	// DamperHandbacks is how many hand-backs inside the damper window make the next one damped.
	DamperHandbacks = 2
	// DamperWindow is the damper window in ticks: the damped state ends after this many ticks with no
	// switch. DESIGN.md fixes the count of hand-backs and not the window, so this length is the plan's
	// to state and the owner's to overrule.
	DamperWindow = 360
	// RunCap stops a run's count growing, so a seat online for ever cannot overflow it.
	RunCap = 1000
)

// Run is a seat's consecutive equal readings, online or not online; the zero value is no run.
type Run struct {
	Presence Presence
	Count    int
}

// Seat is what the roster says of one of the two seats.
type Seat struct {
	Handle string
	// Gone is a seat that is parked or lost: absent at once, and never a target.
	Gone bool
	// OldKit is a seat whose reported kit predates the roster key, which is not promoted.
	OldKit bool
}

// Declared is the team's declaration: the primary, and the one standby ("" when none is declared).
type Declared struct {
	Primary, Standby string
}

// Switch is a change of the acting coordinator: the seat to demote ("" when it is already demoted)
// and the seat to promote.
type Switch struct {
	Demote, Promote string
}

// Facts are what the declaration and the roster say now.
type Facts struct {
	Declared Declared
	// Acting is the seat whose role is coordinator now, "" when none is.
	Acting string
	// Pending is a switch recorded and not finished.
	Pending *Switch
	// Returning is the marker that the primary is back and leads again after the wait.
	Returning bool
	// Primary and Standby are the roster's facts of the two seats.
	Primary, Standby Seat
}

// State is what the tick saves between runs, in a file of its own: each seat's run, how many
// hand-backs the damper window holds, and the ticks since the last switch.
type State struct {
	Primary, Standby Run
	Handbacks        int
	Quiet            int
}

// Reading is one tick's readings of the two seats. Break says the runs do not continue: a gap of more
// than three tick periods, or a homeserver restart.
type Reading struct {
	Primary, Standby Presence
	Break            bool
}

// Kind is what the tick is to do.
type Kind string

// The kinds of decision; the zero value is to do nothing.
const (
	KindNone              Kind = ""
	KindSwitch            Kind = "switch"
	KindFinish            Kind = "finish"
	KindSetReturning      Kind = "set-returning"
	KindWithdrawReturning Kind = "withdraw-returning"
)

// Reason says why a switch is made, for the notice and the status record.
type Reason string

// The reasons.
const (
	ReasonNone             Reason = ""
	ReasonPrimaryAbsent    Reason = "primary-absent"
	ReasonPrimaryBack      Reason = "primary-back"
	ReasonStandInGone      Reason = "stand-in-gone"
	ReasonTargetIneligible Reason = "target-ineligible"
)

// Decision is the tick's act. Damped says the damper holds, which the status record carries.
type Decision struct {
	Kind   Kind
	Switch Switch
	Reason Reason
	Damped bool
}
