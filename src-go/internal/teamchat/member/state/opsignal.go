package state

import (
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// MaxOperatorSignal bounds operator-signal.json.
const MaxOperatorSignal = 1 << 10

const operatorSignalFile = "operator-signal.json"

// maxSignalMinutes is notify's own bound on a warning's minutes (a week).
const maxSignalMinutes = 7 * 24 * 60

// The operator signals a host seat is told of: a reboot or shutdown warning, and its withdrawal.
const (
	SignalRebootWarning   = proto.SignalRebootWarning
	SignalShutdownWarning = proto.SignalShutdownWarning
	SignalRebootCancelled = proto.SignalRebootCancelled
)

var (
	signalKinds = []string{SignalRebootWarning, SignalShutdownWarning, SignalRebootCancelled}
	signalIDRe  = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// OperatorSignal is operator-signal.json (Plan 00265 R87): the signal `ccy-sessions notify`
// gave the machine, written into a host seat's control directory beside desired.json, where
// its keeper watches. ID tells one signal from the next, so each is delivered once; a
// warning's Minutes is at least 1, a withdrawal's 0.
type OperatorSignal struct {
	V       int    `json:"v"`
	Kind    string `json:"kind"`
	Minutes int    `json:"minutes"`
	AtMS    int64  `json:"at_ms"`
	ID      string `json:"id"`
}

// SignalIDRule is the rule id breaks as a signal's id, "" for none.
func SignalIDRule(id string) string {
	if signalIDRe.MatchString(id) {
		return ""
	}
	return "id is not 16 hex digits"
}

// CancelFresh is how long after it was given a withdrawal is still told.
const CancelFresh = 10 * time.Minute

// UntilMS is the wall time, in milliseconds, up to which s is told: a warning until its minutes
// run out, a withdrawal for CancelFresh. A signal that breaks the file's rules has none: its
// minutes are refused above a week there, which keeps the sum inside int64.
func (s OperatorSignal) UntilMS() (int64, error) {
	if rule := s.Rule(); rule != "" {
		return 0, fmt.Errorf("the operator signal %s has no time: %s", s.ID, rule)
	}
	if s.Kind == SignalRebootCancelled {
		return s.AtMS + CancelFresh.Milliseconds(), nil
	}
	return s.AtMS + int64(s.Minutes)*time.Minute.Milliseconds(), nil
}

// Encode is the file's bytes.
func (s OperatorSignal) Encode() ([]byte, error) {
	s.V = Version
	return encode(operatorSignalFile, s, DecodeOperatorSignal)
}

// DecodeOperatorSignal reads operator-signal.json strictly.
func DecodeOperatorSignal(data []byte) (OperatorSignal, error) {
	var s OperatorSignal
	if err := decodeStrict(operatorSignalFile, data, MaxOperatorSignal, &s, func(c *rules) { s.check(c) }); err != nil {
		return OperatorSignal{}, err
	}
	return s, nil
}

// Rule is the first rule s breaks as the file's grammar has it, "" for none: the control
// message carrying it is judged by the same rules.
func (s OperatorSignal) Rule() string {
	c := &rules{}
	c.need(s.V == Version, "v is not 1")
	s.check(c)
	return c.rule
}

func (s OperatorSignal) check(c *rules) {
	c.need(slices.Contains(signalKinds, s.Kind), "kind is not reboot-warning, shutdown-warning or reboot-cancelled")
	if s.Kind == SignalRebootCancelled {
		c.need(s.Minutes == 0, "a withdrawal's minutes is not 0")
	} else {
		c.need(s.Minutes >= 1 && s.Minutes <= maxSignalMinutes, "a warning's minutes is not 1 to a week")
	}
	c.need(validMS(s.AtMS) && s.AtMS > 0, "at_ms is not a time")
	if rule := SignalIDRule(s.ID); rule != "" {
		c.need(false, rule)
	}
}
