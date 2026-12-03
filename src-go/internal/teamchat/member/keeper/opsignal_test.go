package keeper

import (
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
)

const (
	signalA = "000000000000000a"
	signalB = "000000000000000b"
	signalC = "000000000000000c"
)

// writeSignal places operator-signal.json in the control directory, as ccy-sessions notify
// does, with mode.
func (w *world) writeSignal(s state.OperatorSignal, mode os.FileMode) {
	w.t.Helper()
	data, err := s.Encode()
	mustDo(w.t, err)
	tmp := w.desired + "/.signal.tmp"
	mustDo(w.t, os.WriteFile(tmp, data, 0o600))
	mustDo(w.t, os.Chmod(tmp, mode))
	mustDo(w.t, os.Rename(tmp, w.desired+"/operator-signal.json"))
	w.watch.events <- WatchEvent{Name: "operator-signal.json", Op: unix.IN_MOVED_TO}
}

// R87: the operator's signal in the control directory goes to the link once per id; a warning
// whose minutes have run out, a withdrawal long past, or a file another account could have
// written is not sent.
func TestOperatorSignalGoesToTheLinkOncePerID(t *testing.T) {
	w, l, c, res := claudeWorld(t)
	warning := state.OperatorSignal{Kind: state.SignalRebootWarning, Minutes: 5, AtMS: wallStart, ID: signalA}
	w.writeSignal(warning, 0o600)
	if s := l.expect(t, wire.KindSignal).Signal; s.ID != signalA || s.Kind != state.SignalRebootWarning || s.Minutes != 5 {
		t.Fatalf("signal %+v", s)
	}
	w.writeSignal(warning, 0o600)
	stale := state.OperatorSignal{Kind: state.SignalRebootWarning, Minutes: 5, AtMS: wallStart - (6 * time.Minute).Milliseconds(), ID: signalC}
	w.writeSignal(stale, 0o600)
	w.logged("is past its time", 1)
	untrusted := state.OperatorSignal{Kind: state.SignalRebootCancelled, AtMS: wallStart, ID: signalC}
	w.writeSignal(untrusted, 0o662)
	w.logged("the operator signal could not be read", 1)
	w.writeSignal(state.OperatorSignal{Kind: state.SignalRebootCancelled, AtMS: wallStart, ID: signalB}, 0o600)
	if s := l.expect(t, wire.KindSignal).Signal; s.ID != signalB || s.Kind != state.SignalRebootCancelled {
		t.Fatalf("the withdrawal %+v; the same id, a stale or an untrusted signal was sent", s)
	}
	c.code(0)
	ended(t, l, res, wire.EndExit, 0, 0)
}

// R87: a signal read while no link is up (here, at launch) is given to the link when it
// starts, and not again to a link restarted after it was told.
func TestOperatorSignalWaitsForTheLink(t *testing.T) {
	w := newWorld(t, claudeLaunch...)
	w.writeDesired(desiredJSON(1, state.InboundAccept))
	data, err := state.OperatorSignal{Kind: state.SignalShutdownWarning, Minutes: 3, AtMS: wallStart, ID: signalA}.Encode()
	mustDo(t, err)
	mustDo(t, os.WriteFile(w.desired+"/operator-signal.json", data, 0o600))
	l, c, res := w.running(0)
	if s := l.expect(t, wire.KindSignal).Signal; s.ID != signalA {
		t.Fatalf("signal %+v", s)
	}
	c.code(0)
	ended(t, l, res, wire.EndExit, 0, 0)
}
