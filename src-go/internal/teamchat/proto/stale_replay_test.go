package proto

import (
	"slices"
	"testing"
)

// Task 3.2: an entry delivered late says so, after its `sent:` line, and a TIMEOUT, which the
// link makes itself, is never late.
func TestALateEntrySaysSo(t *testing.T) {
	e := peerEntry()
	e.Late = true
	lines := mustLines(t, e)
	if !slices.Contains(lines, lateLine) {
		t.Fatalf("a late entry has no %q:\n%v", lateLine, lines)
	}
	if slices.Contains(mustLines(t, peerEntry()), lateLine) {
		t.Fatal("an entry not late says it is")
	}
	timeout := timeoutEntry()
	timeout.Late = true
	if _, err := timeout.Lines(); slotOf(err) != "late" {
		t.Fatalf("a late TIMEOUT: %v, want the late slot refused", err)
	}
}

// Plan 00267 Task 3.2 (rows 20 and 38, the coordinator's decision of 26 Nov): staleness never
// drops an addressed item judged on replay. It is delivered marked late; a ping whose verb waits
// for an answer, whose sender has had its TIMEOUT, bounces `expired`. Judged live, a stale item
// is still a `stale` drop.
func TestAStaleItemOnReplayIsDeliveredLate(t *testing.T) {
	const day = 86_400_001
	for name, tc := range map[string]struct {
		self, event      string
		outcome          Outcome
		reason, kind     string
		late, stillStale bool
	}{
		"human":        {workerID, event(aliceID, day, humanContent(mention(workerID))), Deliver, "", KindHuman, true, true},
		"agent text":   {coordID, event(workerID, day, textContent([]string{coordID}, "")), Deliver, "", KindPeer, true, true},
		"a done":       {coordID, event(workerID, day, pingContent(VerbDone, []string{coordID}, commitRef, "")), Deliver, "", KindPing, true, true},
		"a review":     {coordID, event(workerID, 900_001, pingContent("review", []string{coordID}, commitRef, "")), Drop, ReasonExpired, "", false, true},
		"a fresh text": {coordID, event(workerID, 0, textContent([]string{coordID}, "")), Deliver, "", KindPeer, false, false},
	} {
		ev := mustParse(t, tc.event)
		j := judge(t, tc.self, PurposeMain)
		j.Replayed = true
		v := j.Judge(ev)
		if v.Outcome != tc.outcome || v.Reason != tc.reason || v.Kind != tc.kind || v.Late != tc.late {
			t.Errorf("%s on replay: %v %q %q late %v; want %v %q %q late %v", name, v.Outcome, v.Reason, v.Kind, v.Late, tc.outcome, tc.reason, tc.kind, tc.late)
		}
		live := judge(t, tc.self, PurposeMain).Judge(ev)
		if stale := live.Outcome == Drop && live.Reason == ReasonStale; stale != tc.stillStale || live.Late {
			t.Errorf("%s live: %v %q late %v; want stale %v", name, live.Outcome, live.Reason, live.Late, tc.stillStale)
		}
	}
}
