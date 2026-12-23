package proto

// DirectAllowed is whether the coordinator may ask the humans directly: always when the team has
// no active liaison, else once the newest open question has waited out the hand-off timeout, the roster's
// liaison_handoff_s (Plan 00004 D3, D7). The first result is the seconds still to wait when it may
// not (the whole timeout when nothing waits yet), 0 when it may.
func DirectAllowed(r Roster, x *QuestionIndex, nowMs int64) (int64, bool) {
	if _, active := r.Liaison(); !active {
		return 0, true
	}
	timeoutS := r.Limits.LiaisonHandoffS
	wait, pending := x.HandoffWait(nowMs, timeoutS)
	switch {
	case !pending:
		return timeoutS, false
	case wait > 0:
		return wait, false
	}
	return 0, true
}

// AsParked is a copy of the roster in which member id is parked: the roster as the hand-off reads
// it once presence has found that liaison absent (D10, issue 148), so Liaison names no active
// liaison. The roster it is taken from is not changed, and an id that is no member changes nothing.
func (r Roster) AsParked(id string) Roster {
	m, ok := r.Members[id]
	if !ok {
		return r
	}
	members := make(map[string]RosterMember, len(r.Members))
	for k, v := range r.Members {
		members[k] = v
	}
	m.Parked = true
	members[id] = m
	r.Members = members
	return r
}

// HandoffWait is the seconds left before the newest question still open and unanswered has waited
// timeoutS seconds: 0 once it has. The newest, not the oldest: a question left open from before
// (asked while the liaison was away, say) has long outwaited the limit and must not open --direct
// for the questions asked since (issue 148). The time is the question event's own
// origin_server_ts, so the coordinator keeps no clock of its own. pending is false when no
// question waits. A question the coordinator placed and no echo has been folded for is not counted.
func (x *QuestionIndex) HandoffWait(nowMs, timeoutS int64) (int64, bool) {
	var newest int64
	pending := false
	for _, n := range x.numbers() {
		q := x.questions[n]
		if q == nil || q.State() != QuestionOpen {
			continue
		}
		if !pending || q.AskedMs > newest {
			newest, pending = q.AskedMs, true
		}
	}
	if !pending {
		return 0, false
	}
	leftMs := newest + timeoutS*1000 - nowMs
	if leftMs <= 0 {
		return 0, true
	}
	return (leftMs + 999) / 1000, true
}
