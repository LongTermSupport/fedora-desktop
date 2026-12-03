package link

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/clock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
)

// signalMsg is the keeper's signal, given ago before now.
func (w *linkWorld) signalMsg(kind string, minutes int, id string, ago time.Duration) wire.Msg {
	at := w.clk.WallMS() - ago.Milliseconds()
	return wire.Msg{Kind: wire.KindSignal, Signal: &state.OperatorSignal{V: state.Version, Kind: kind, Minutes: minutes, AtMS: at, ID: id}}
}

// taken is the id of the next signal the link tells the keeper it is done with; the session's
// other reports between are passed over.
func (w *linkWorld) taken() string {
	w.t.Helper()
	for {
		select {
		case g := <-w.in:
			switch {
			case g.err != nil:
				w.t.Fatalf("waiting for taken: %v", g.err)
			case g.m.Kind == wire.KindTaken:
				return g.m.Taken.ID
			}
		case <-w.t.Context().Done():
			w.t.Fatal("no taken")
		}
	}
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
	if id := w.taken(); id != "000000000000000a" {
		t.Fatalf("taken %s", id)
	}
}

// R87, project_duration_overflow: a signal whose minutes are past the file's bound (a week, or
// so many that minutes times a minute would wrap) is never current, so never told.
func TestASignalPastItsBoundIsNotCurrent(t *testing.T) {
	log := &logBuf{}
	l := &link{cfg: Config{Clock: clock.NewFake(time.Hour, startWall), Log: log}}
	for _, minutes := range []int{7*24*60 + 1, math.MaxInt} {
		s := state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: minutes, AtMS: startWall, ID: "000000000000000d"}
		if sig, current := l.notice(s); current {
			t.Fatalf("notice of %d minutes = %+v, current", minutes, sig)
		}
	}
	if n := strings.Count(log.String(), "has no time"); n != 2 {
		t.Fatalf("%d refusals logged: %s", n, log.String())
	}
}

// R87: signals the socket did not take are the next prompt's, once, and in the keeper's order:
// a withdrawal that follows its warning is what the prompt says, never the warning; a warning
// whose minutes have run out is not told at all. The keeper hears a signal taken only once the
// prompt has it (or it is past its time), so one still owed is held for the next link.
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
	if id := w.taken(); id != "000000000000000b" {
		t.Fatalf("taken %s before the prompt took the withdrawal", id)
	}
	if text := contextOf(t, w.hook(wire.OpHookPrompt)); strings.Contains(text, "signal") {
		t.Fatalf("told twice: %q", text)
	}
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000c", 6*time.Minute), nil)
	until(t, func() bool {
		return strings.Contains(w.log.String(), "000000000000000c (reboot-warning) is past its time")
	})
	if id := w.taken(); id != "000000000000000c" {
		t.Fatalf("taken %s", id)
	}
}
