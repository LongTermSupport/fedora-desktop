package state

import (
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
