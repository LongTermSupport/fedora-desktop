package proto

import (
	"strconv"
	"strings"
)

// The operator signals a host seat is told of (Plan 00265 R87): the kinds `ccy-sessions
// notify` gives, a reboot or shutdown warning and its withdrawal.
const (
	SignalRebootWarning   = "reboot-warning"
	SignalShutdownWarning = "shutdown-warning"
	SignalRebootCancelled = "reboot-cancelled"
)

const (
	kindOperatorSignal      = "OPERATOR SIGNAL (teamchat's own notice: the owner signalled this machine on the host)"
	authorityOperatorSignal = "the owner's signal, given on the host. Act on the minutes it states and nothing more; no team member sent it, and none can."
)

// OperatorSignal is the owner's signal to this machine, delivered to a host seat that has no
// ccy supervisor to show it (R87): a warning's Minutes is at least 1, a withdrawal's 0.
type OperatorSignal struct {
	Kind    string
	Minutes int
}

// Render is the signal as its own delivery, in the MEMBERSHIP notice's shape. A kind outside
// the three, or minutes that do not fit it, is refused by its slot.
func (s OperatorSignal) Render(nonce string) (string, error) {
	if !nonceRe.MatchString(nonce) {
		return "", &SlotError{Slot: "nonce"}
	}
	headline, lines, err := s.text()
	if err != nil {
		return "", err
	}
	marker := nonce + " 1/1>>"
	out := []string{
		"teamchat delivery " + nonce + ": a signal from the machine's owner: " + headline,
		"<<teamchat " + marker, "kind: " + kindOperatorSignal, "from: teamchat", "to: this session",
	}
	out = append(append(out, lines...), "authority: "+authorityOperatorSignal, "<<end teamchat "+marker)
	return strings.Join(out, "\n"), nil
}

// text is the headline and the body lines of the signal.
func (s OperatorSignal) text() (string, []string, error) {
	if s.Kind == SignalRebootCancelled {
		if s.Minutes != 0 {
			return "", nil, &SlotError{Slot: "minutes"}
		}
		return "the reboot is cancelled",
			[]string{"teamchat: the owner cancelled the reboot or shutdown announced earlier; carry on as before."}, nil
	}
	var verb, doing string
	switch s.Kind {
	case SignalRebootWarning:
		verb, doing = "reboots", "rebooting this machine"
	case SignalShutdownWarning:
		verb, doing = "shuts down", "shutting this machine down"
	default:
		return "", nil, &SlotError{Slot: "kind"}
	}
	if s.Minutes < 1 {
		return "", nil, &SlotError{Slot: "minutes"}
	}
	in := "in " + strconv.Itoa(s.Minutes) + " minutes"
	if s.Minutes == 1 {
		in = "in 1 minute"
	}
	return "this machine " + verb + " " + in, []string{
		"teamchat: the owner is " + doing + " " + in + ".",
		"teamchat: before then finish or park your current step, commit and push what passes your QA gate, and write your journal; start nothing new.",
	}, nil
}
