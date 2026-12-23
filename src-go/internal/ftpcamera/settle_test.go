package ftpcamera

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 23, 9, 30, 0, 0, time.UTC)

func at(secs int) time.Time { return t0.Add(time.Duration(secs) * time.Second) }

const window = 10 * time.Second

// Issue 722: a file whose transfer closed is handled only once nothing has touched it for the
// window; before then it is not ready.
func TestSettledOnlyAfterTheWindow(t *testing.T) {
	s := newSettler(window)
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(0)})
	if got := s.ready(at(9)); len(got) != 0 {
		t.Fatalf("ready after 9 s = %v, want none", got)
	}
	got := s.ready(at(10))
	if len(got) != 1 || got[0].name != "DSC1.JPG" {
		t.Fatalf("ready after the window = %v, want DSC1.JPG", got)
	}
	if again := s.ready(at(30)); len(again) != 0 {
		t.Fatalf("a settled file is reported once, got %v again", again)
	}
}

// A file closed and then reopened and growing is not ready until it closes again and settles.
func TestReopenedFileIsNotReadyWhileGrowing(t *testing.T) {
	s := newSettler(window)
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(0)})
	s.event(fsEvent{kind: evModify, name: "DSC1.JPG", at: at(5)})
	if got := s.ready(at(40)); len(got) != 0 {
		t.Fatalf("a file still being written is ready: %v", got)
	}
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(41)})
	if got := s.ready(at(50)); len(got) != 0 {
		t.Fatalf("ready 9 s after its second close: %v", got)
	}
	if got := s.ready(at(51)); len(got) != 1 {
		t.Fatalf("ready after its second close and the window = %v, want one", got)
	}
}

// A resend of the same name truncates and rewrites it: only a modify event says so, and it
// restarts the wait.
func TestResendOfTheSameNameRestartsTheWait(t *testing.T) {
	s := newSettler(window)
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(0)})
	s.event(fsEvent{kind: evModify, name: "DSC1.JPG", at: at(9)})
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(12)})
	if got := s.ready(at(10)); len(got) != 0 {
		t.Fatalf("ready on the first close's window although a resend began: %v", got)
	}
	if got := s.ready(at(22)); len(got) != 1 {
		t.Fatalf("ready after the resend's own window = %v, want one", got)
	}
}

// The rate is measured from the first create or modify event of the transfer to its close.
func TestRateIsMeasuredFromTheFirstWriteEvent(t *testing.T) {
	s := newSettler(window)
	s.event(fsEvent{kind: evCreate, name: "DSC1.JPG", at: at(0)})
	s.event(fsEvent{kind: evModify, name: "DSC1.JPG", at: at(1)})
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(4)})
	got := s.ready(at(14))
	if len(got) != 1 {
		t.Fatalf("ready = %v, want one", got)
	}
	kbs, ok := got[0].rate(4 * 1024 * 1024)
	if !ok || kbs != 1024 {
		t.Fatalf("rate = %v, %v; want 1024 KB/s from create to close", kbs, ok)
	}
}

// A file whose first write the watch did not see has no measured rate: it is said so, not guessed.
func TestNoStartEventGivesNoRate(t *testing.T) {
	s := newSettler(window)
	s.event(fsEvent{kind: evClose, name: "DSC1.JPG", at: at(4)})
	got := s.ready(at(14))
	if len(got) != 1 {
		t.Fatalf("ready = %v, want one", got)
	}
	if _, ok := got[0].rate(4 * 1024 * 1024); ok {
		t.Fatal("a rate was given for a transfer whose start was not seen")
	}
}

// A stop leaves closed files that had not yet settled: drain hands them over, and not the
// ones still being written.
func TestDrainTakesClosedFilesNotYetSettled(t *testing.T) {
	s := newSettler(window)
	s.event(fsEvent{kind: evClose, name: "A.JPG", at: at(1)})
	s.event(fsEvent{kind: evCreate, name: "B.JPG", at: at(2)})
	got := s.drain()
	if len(got) != 1 || got[0].name != "A.JPG" {
		t.Fatalf("drain = %v, want A.JPG only", got)
	}
	if again := s.drain(); len(again) != 0 {
		t.Fatalf("drain handed A.JPG over twice: %v", again)
	}
}

// wait says how long until the next closed file settles, so the source sleeps no longer.
func TestWaitIsTheTimeToTheNextSettle(t *testing.T) {
	s := newSettler(window)
	if _, ok := s.wait(at(0)); ok {
		t.Fatal("wait with nothing pending says there is something to wait for")
	}
	s.event(fsEvent{kind: evClose, name: "A.JPG", at: at(2)})
	s.event(fsEvent{kind: evClose, name: "B.JPG", at: at(5)})
	d, ok := s.wait(at(6))
	if !ok || d != 6*time.Second {
		t.Fatalf("wait = %v, %v; want 6s (A settles at 12)", d, ok)
	}
	s.event(fsEvent{kind: evCreate, name: "C.JPG", at: at(6)})
	if d, ok = s.wait(at(6)); !ok || d != 6*time.Second {
		t.Fatalf("a file still open must not set the wait: %v, %v", d, ok)
	}
}
