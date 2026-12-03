package wsi

import "testing"

func TestW19ARecordingThatCannotBeLookedAtIsNotReportedMissing(t *testing.T) {
	k := newKit(t)
	k.linkLoop = true
	if code := k.exec("--session-token", "t"); code != 1 {
		t.Fatalf("exit %d, want 1; stderr %s", code, k.errb.String())
	}
	k.wantStderr("Recording file cannot be looked at: " + k.wav())
}
