package proto

import (
	"slices"
	"strings"
)

// Need is whether a ping field is required, forbidden or optional for a verb.
type Need int

// The three needs of A 8.1's table.
const (
	Forbidden Need = iota
	Required
	Optional
)

// The verbs of A 8.1 that this package names.
const (
	VerbHalt     = "halt"
	VerbWindDown = "wind-down"
	VerbShutDown = "shut-down"
	VerbCheck    = "check"
	VerbAck      = "ack"
	VerbNack     = "nack"
	VerbDone     = "done"
	VerbBlocked  = "blocked"
)

// VerbRule is one row of A 8.1's verb table. Forms nil means any form; "Reply relation" is
// the answer form of A 7.2.
type VerbRule struct {
	Ref           Need
	Forms         []string
	Relation      Need
	Senders       []SenderClass
	ExpectsAnswer bool
	External      bool
}

// AllowsForm is whether a reference of this form may go with the verb.
func (v VerbRule) AllowsForm(form string) bool {
	return v.Ref != Forbidden && (v.Forms == nil || slices.Contains(v.Forms, form))
}

// RefForms are the forms the verb's reference may take, in A 9.1's order; nil for a verb that
// takes none.
func (v VerbRule) RefForms() []string {
	var forms []string
	for _, form := range RefForms {
		if v.AllowsForm(form) {
			forms = append(forms, form)
		}
	}
	return forms
}

// SentBy is whether a sender of this class may send the verb.
func (v VerbRule) SentBy(c SenderClass) bool { return slices.Contains(v.Senders, c) }

// SentByAMember is whether a coordinator or a worker may send the verb.
func (v VerbRule) SentByAMember() bool {
	return v.SentBy(SenderCoordinator) || v.SentBy(SenderWorker)
}

// probeOnly is whether verb is in the table and no coordinator or worker may send it.
func probeOnly(verb string) bool {
	rule, known := Verbs[verb]
	return known && !rule.SentByAMember()
}

// probeOnlyPrefix starts the Detail of a role refusal for a verb only the probe sends.
const probeOnlyPrefix = "the probe's verb: "

// ProbeOnlyDetail is the Detail of a role refusal of verb when no member may send it (the probe's
// `check`), so the refusal's message can say so.
func ProbeOnlyDetail(verb string) string { return probeOnlyPrefix + verb }

// ProbeOnlyVerb is the verb a role refusal's Detail names as the probe's, and whether it names one.
func ProbeOnlyVerb(detail string) (string, bool) {
	verb, ok := strings.CutPrefix(detail, probeOnlyPrefix)
	return verb, ok && verb != ""
}

var (
	coordinatorOnly   = []SenderClass{SenderCoordinator}
	coordinatorWorker = []SenderClass{SenderCoordinator, SenderWorker}
)

// Verbs is A 8.1's closed verb table. "Any role" is a coordinator or a worker: the probe sends
// `check` and nothing else (A 6.7).
var Verbs = map[string]VerbRule{
	"fetch":      {Required, []string{RefPath, RefCommit}, Forbidden, coordinatorOnly, true, true},
	"sync":       {Required, []string{RefPath, RefCommit}, Forbidden, coordinatorOnly, true, false},
	"review":     {Required, []string{RefPath, RefCommit, RefPR}, Forbidden, coordinatorWorker, true, true},
	"run-qa":     {Required, []string{RefCommit, RefPR}, Forbidden, coordinatorWorker, true, false},
	VerbHalt:     {Forbidden, nil, Forbidden, coordinatorOnly, true, false},
	VerbWindDown: {Forbidden, nil, Forbidden, coordinatorOnly, true, false},
	VerbShutDown: {Forbidden, nil, Forbidden, coordinatorOnly, true, false},
	VerbCheck:    {Forbidden, nil, Forbidden, []SenderClass{SenderProbe}, true, false},
	VerbTokens:   {Forbidden, nil, Forbidden, coordinatorOnly, true, false},
	VerbAck:      {Forbidden, nil, Required, coordinatorWorker, false, false},
	VerbNack:     {Optional, nil, Required, coordinatorWorker, false, true},
	VerbDone:     {Required, nil, Optional, coordinatorWorker, false, true},
	VerbBlocked:  {Required, nil, Optional, coordinatorWorker, false, true},
}

// IsAnswerVerb is whether a verb can answer a ping (A 8.2).
func IsAnswerVerb(verb string) bool {
	return verb == VerbAck || verb == VerbNack || verb == VerbDone || verb == VerbBlocked
}

// AddressableFor is whether id may be in the `to` of a ping with this verb (A 8.1): a
// non-parked coordinator or worker; for an answer verb also a listed human, and the probe
// when the answer is to its own `check` (probeCheck); for `check`, also the probe itself.
func (r Roster) AddressableFor(verb, id string, probeCheck bool) bool {
	if r.AddressableAgent(id) {
		return true
	}
	isProbe := r.Members[id].Role == RoleProbe
	switch {
	case IsAnswerVerb(verb):
		return r.IsHuman(id) || (isProbe && probeCheck)
	case verb == VerbCheck:
		return isProbe
	}
	return false
}

// timeoutGraceMs is one long-poll interval: an answer the server already holds has had one sync
// to arrive (A 8.3).
const timeoutGraceMs = 30_000

// answerTimeoutS is the verb's timeout: halt_ack_timeout_s for `halt`, ack_timeout_s for the
// rest that expect an answer; false for a verb that expects none.
func answerTimeoutS(verb string, l Limits) (int64, bool) {
	if !Verbs[verb].ExpectsAnswer {
		return 0, false
	}
	switch verb {
	case VerbHalt:
		return l.HaltAckTimeoutS, true
	case VerbWindDown, VerbShutDown:
		return l.WindDownAckTimeoutS, true
	}
	return l.AckTimeoutS, true
}

// PingDeadlineMs is a ping's deadline: its own origin_server_ts plus its verb's timeout
// (A 8.2); false for a verb that expects no answer.
func PingDeadlineMs(originTs int64, verb string, l Limits) (int64, bool) {
	s, ok := answerTimeoutS(verb, l)
	return originTs + s*1000, ok
}

// AnswerOnTime is whether an answer's origin_server_ts is at or before the deadline (A 8.2).
func AnswerOnTime(answerTs, deadlineMs int64) bool { return answerTs <= deadlineMs }

// TimeoutDue is whether the member's clock has passed the deadline and its grace (A 8.3).
func TimeoutDue(deadlineMs, nowMs int64) bool { return nowMs > deadlineMs+timeoutGraceMs }

// TimeoutKey is a TIMEOUT's key, `<ping event ID>~<addressee localpart>` (A 8.3).
func TimeoutKey(pingID, localpart string) string { return pingID + "~" + localpart }

// PingStale is whether a ping is older than its verb's timeout, ack_timeout_s for a verb that
// expects no answer, when first judged (A 8.5). An unknown verb is never stale: it is dropped
// `verb` first.
func PingStale(originTs int64, verb string, nowMs int64, l Limits) bool {
	if _, known := Verbs[verb]; !known {
		return false
	}
	s, ok := answerTimeoutS(verb, l)
	if !ok {
		s = l.AckTimeoutS
	}
	return nowMs-originTs > s*1000
}

// WaitsOnSender is whether a verb means something only while its sender waits for the answer
// (`halt`, `sync`): once its timeout has passed, the sender has given up (Plan 00267 Task 3.2).
func WaitsOnSender(verb string) bool { return verb == VerbHalt || verb == "sync" }

// TextStale is whether a human message or agent text is older than human_max_age_s (A 8.5).
func TextStale(originTs, nowMs int64, l Limits) bool {
	return nowMs-originTs > l.HumanMaxAgeS*1000
}
