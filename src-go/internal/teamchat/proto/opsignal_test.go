package proto

import (
	"errors"
	"strings"
	"testing"
)

// R87: the operator's signal to a host seat renders as teamchat's own delivery: a warning
// states its kind and minutes, a withdrawal says the reboot is off, and each carries the same
// bounded authority line.
func TestOperatorSignalRenders(t *testing.T) {
	for _, c := range []struct {
		sig       OperatorSignal
		headline  string
		statement string
	}{
		{
			sig: OperatorSignal{Kind: SignalRebootWarning, Minutes: 5}, headline: "this machine reboots in 5 minutes",
			statement: "teamchat: the owner is rebooting this machine in 5 minutes.",
		},
		{
			sig: OperatorSignal{Kind: SignalShutdownWarning, Minutes: 1}, headline: "this machine shuts down in 1 minute",
			statement: "teamchat: the owner is shutting this machine down in 1 minute.",
		},
		{
			sig: OperatorSignal{Kind: SignalRebootCancelled}, headline: "the reboot is cancelled",
			statement: "teamchat: the owner cancelled the reboot or shutdown announced earlier; carry on as before.",
		},
	} {
		text, err := c.sig.Render("0a1b2c3d")
		if err != nil {
			t.Fatalf("%+v: %v", c.sig, err)
		}
		lines := strings.Split(text, "\n")
		want := []string{
			"teamchat delivery 0a1b2c3d: a signal from the machine's owner: " + c.headline,
			"<<teamchat 0a1b2c3d 1/1>>", "kind: " + kindOperatorSignal, "from: teamchat", "to: this session",
			c.statement,
		}
		if c.sig.Kind != SignalRebootCancelled {
			want = append(want, "teamchat: before then finish or park your current step, commit and push what passes your QA gate, and write your journal; start nothing new.")
		}
		want = append(want, "authority: "+authorityOperatorSignal, "<<end teamchat 0a1b2c3d 1/1>>")
		if strings.Join(lines, "\n") != strings.Join(want, "\n") {
			t.Errorf("%+v rendered\n%s\nwant\n%s", c.sig, text, strings.Join(want, "\n"))
		}
	}
}

func TestOperatorSignalRefusesABadSlot(t *testing.T) {
	for _, c := range []struct {
		sig   OperatorSignal
		nonce string
		slot  string
	}{
		{OperatorSignal{Kind: SignalRebootWarning, Minutes: 5}, "SECRET", "nonce"},
		{OperatorSignal{Kind: "SECRET", Minutes: 5}, "0a1b2c3d", "kind"},
		{OperatorSignal{Kind: SignalRebootWarning}, "0a1b2c3d", "minutes"},
		{OperatorSignal{Kind: SignalRebootCancelled, Minutes: 3}, "0a1b2c3d", "minutes"},
	} {
		_, err := c.sig.Render(c.nonce)
		if se, ok := errors.AsType[*SlotError](err); !ok || se.Slot != c.slot {
			t.Errorf("%+v with nonce %q: %v, want a %s slot error", c.sig, c.nonce, err, c.slot)
		}
	}
}
