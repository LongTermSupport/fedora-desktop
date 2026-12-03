package link

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
)

// signalMsg is the keeper's signal, given ago before now.
func (w *linkWorld) signalMsg(kind string, minutes int, id string, ago time.Duration) wire.Msg {
	at := w.clk.WallMS() - ago.Milliseconds()
	return wire.Msg{Kind: wire.KindSignal, Signal: &state.OperatorSignal{V: state.Version, Kind: kind, Minutes: minutes, AtMS: at, ID: id}}
}

// R87: the keeper's operator signal reaches an idle session on its inbox socket, as its own
// delivery, at once, with the minutes left since it was given.
func TestAnOperatorSignalIsDelivered(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000a", 2*time.Minute), nil)
	text := w.notice(in)
	for _, want := range []string{"a signal from the machine's owner: this machine reboots in 3 minutes", "authority: the owner's signal"} {
		if !strings.Contains(text, want) {
			t.Fatalf("signal %q lacks %q", text, want)
		}
	}
}

// R87: signals the socket did not take are the next prompt's, once, and in the keeper's order:
// a withdrawal that follows its warning is what the prompt says, never the warning; a warning
// whose minutes have run out is not told at all.
func TestAnUndeliveredSignalIsThePrompts(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	in.Refuse()
	l := w.link()
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000a", 0), nil)
	w.send(w.signalMsg(state.SignalRebootCancelled, 0, "000000000000000b", 0), nil)
	until(t, func() bool {
		s := l.owedSignal.Load()
		return s != nil && s.ID == "000000000000000b"
	})
	text := contextOf(t, w.hook(wire.OpHookPrompt))
	if !strings.Contains(text, "a signal from the machine's owner: the reboot is cancelled") || strings.Contains(text, "reboots in") {
		t.Fatalf("prompt %q", text)
	}
	if text := contextOf(t, w.hook(wire.OpHookPrompt)); strings.Contains(text, "signal") {
		t.Fatalf("told twice: %q", text)
	}
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000c", 6*time.Minute), nil)
	until(t, func() bool {
		return strings.Contains(w.log.String(), "000000000000000c (reboot-warning) is past its time")
	})
}
