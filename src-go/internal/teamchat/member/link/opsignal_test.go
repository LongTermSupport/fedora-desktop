package link

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
)

func signalMsg(kind string, minutes int, id string) wire.Msg {
	return wire.Msg{Kind: wire.KindSignal, Signal: &state.OperatorSignal{V: state.Version, Kind: kind, Minutes: minutes, AtMS: 1, ID: id}}
}

// R87: the keeper's operator signal reaches an idle session on its inbox socket, as its own
// delivery, at once.
func TestAnOperatorSignalIsDelivered(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	w.send(signalMsg(state.SignalRebootWarning, 5, "000000000000000a"), nil)
	text := w.notice(in)
	for _, want := range []string{"a signal from the machine's owner: this machine reboots in 5 minutes", "authority: the owner's signal"} {
		if !strings.Contains(text, want) {
			t.Fatalf("signal %q lacks %q", text, want)
		}
	}
}

// R87: a signal the socket did not take is the next prompt's, once.
func TestAnUndeliveredSignalIsThePrompts(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	in.Refuse()
	l := w.link()
	w.send(signalMsg(state.SignalRebootCancelled, 0, "000000000000000b"), nil)
	until(t, func() bool { return l.owedSignal.Load() != nil })
	text := contextOf(t, w.hook(wire.OpHookPrompt))
	if !strings.Contains(text, "a signal from the machine's owner: the reboot is cancelled") {
		t.Fatalf("prompt %q", text)
	}
	if text := contextOf(t, w.hook(wire.OpHookPrompt)); strings.Contains(text, "signal") {
		t.Fatalf("told twice: %q", text)
	}
}
