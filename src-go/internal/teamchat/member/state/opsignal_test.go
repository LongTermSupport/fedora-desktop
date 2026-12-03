package state

import (
	"math"
	"strings"
	"testing"
)

const opSignalDoc = `{"v":1,"kind":"reboot-warning","minutes":5,"at_ms":1700000000000,"id":"0123456789abcdef"}`

// R87: the operator's signal to a host seat, written by ccy-sessions notify into the seat's
// control directory, read strictly by its keeper.
func TestDecodeOperatorSignal(t *testing.T) {
	cancelled := edit(t, edit(t, opSignalDoc, `"reboot-warning"`, `"reboot-cancelled"`), `"minutes":5`, `"minutes":0`)
	accepts(t, DecodeOperatorSignal, opSignalDoc, cancelled,
		edit(t, opSignalDoc, `"reboot-warning"`, `"shutdown-warning"`))
	s, err := DecodeOperatorSignal([]byte(opSignalDoc))
	if err != nil || s.Kind != SignalRebootWarning || s.Minutes != 5 || s.AtMS != 1700000000000 || s.ID != "0123456789abcdef" {
		t.Fatalf("DecodeOperatorSignal = %+v, %v", s, err)
	}
	strictRefusals(t, operatorSignalFile, opSignalDoc, "minutes", MaxOperatorSignal, DecodeOperatorSignal)
	refusesAll(t, operatorSignalFile, opSignalDoc, DecodeOperatorSignal, []refusal{
		{`"reboot-warning"`, `"SECRET"`, CodeSchema},
		{`"minutes":5`, `"minutes":0`, CodeSchema},
		{`"minutes":5`, `"minutes":10081`, CodeSchema},
		{`"at_ms":1700000000000`, `"at_ms":0`, CodeSchema},
		{`"id":"0123456789abcdef"`, `"id":"SECRET"`, CodeSchema},
		{`"id":"0123456789abcdef"`, `"id":"0123456789ABCDEF"`, CodeSchema},
	})
	refusesAll(t, operatorSignalFile, cancelled, DecodeOperatorSignal, []refusal{
		{`"minutes":0`, `"minutes":5`, CodeSchema},
	})
}

// R87, project_duration_overflow: a signal is told until its warning's minutes run out, or for
// CancelFresh after a withdrawal; a signal that breaks the file's rules (minutes past a week,
// or so many that minutes times a minute would wrap) has no time and is refused.
func TestOperatorSignalUntilMS(t *testing.T) {
	const at = int64(1700000000000)
	id := strings.Repeat("a", 16)
	for _, tc := range []struct {
		s    OperatorSignal
		want int64
	}{
		{OperatorSignal{V: Version, Kind: SignalRebootWarning, Minutes: 5, AtMS: at, ID: id}, at + 5*60_000},
		{OperatorSignal{V: Version, Kind: SignalRebootCancelled, AtMS: at, ID: id}, at + CancelFresh.Milliseconds()},
	} {
		if got, err := tc.s.UntilMS(); err != nil || got != tc.want {
			t.Fatalf("UntilMS(%+v) = %d, %v; want %d", tc.s, got, err, tc.want)
		}
	}
	for _, minutes := range []int{maxSignalMinutes + 1, math.MaxInt} {
		s := OperatorSignal{V: Version, Kind: SignalShutdownWarning, Minutes: minutes, AtMS: at, ID: id}
		if got, err := s.UntilMS(); err == nil {
			t.Fatalf("UntilMS of %d minutes = %d, want a refusal", minutes, got)
		}
	}
}

func TestOperatorSignalEncodeRoundTrips(t *testing.T) {
	s := OperatorSignal{Kind: SignalRebootCancelled, AtMS: 42, ID: strings.Repeat("a", 16)}
	data, err := s.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	back, err := DecodeOperatorSignal(data)
	if err != nil || back != (OperatorSignal{V: Version, Kind: SignalRebootCancelled, AtMS: 42, ID: s.ID}) {
		t.Fatalf("round trip = %+v, %v", back, err)
	}
	if _, err := (OperatorSignal{Kind: SignalRebootWarning, AtMS: 42, ID: s.ID}).Encode(); err == nil {
		t.Fatal("a warning with no minutes encoded")
	}
}
