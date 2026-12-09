package watch

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func (w *world) guard(at time.Time) error {
	w.t.Helper()
	return w.w.Guard(w.t.Context(), at)
}

// W23 is issue 541: an instance went from 0.6 GB to its cap in under four minutes and the
// tripwire captured nothing. The full look is every watch.Interval and reads every process of the
// machine; a climb that crosses the trip line and reaches the kernel's limit between two of them
// is never seen. The guard is the cheap look at an instance already armed, every GuardInterval:
// its scope's memory and nothing else, and on the line the same capture and stop as W17-W19.
func TestW23AnArmedInstanceIsCapturedBetweenTwoFullLooks(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip) // the climb since the full look, which was at base+5s: the next one is due at base+20s
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	if err := w.guard(base.Add(5*time.Second + GuardInterval)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.captured("summary.txt"), "anon+shmem 3221225472") {
		t.Fatalf("the capture does not hold the reading that crossed the line:\n%s", w.captured("summary.txt"))
	}
	if len(w.signals.sent) == 0 || w.signals.sent[0] != syscall.SIGABRT {
		t.Fatalf("signals %v, want SIGABRT first", w.signals.sent)
	}
	if !strings.Contains(w.errOut.String(), "tripped its memory line") {
		t.Fatalf("no line says it tripped: %q", w.errOut.String())
	}
}

func TestW23BelowTheLineTheGuardDoesNothing(t *testing.T) {
	w := newWorld(t)
	w.armed()
	calls := len(w.units.calls)
	if err := w.guard(base.Add(5*time.Second + GuardInterval)); err != nil {
		t.Fatal(err)
	}
	if len(w.signals.sent) != 0 || len(w.units.calls) != calls {
		t.Fatalf("signals %v, unit calls %v", w.signals.sent, w.units.calls)
	}
	entries, err := os.ReadDir(filepath.Dir(w.log()))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "lightning-tripwire-") {
			t.Fatalf("a capture folder %s below the line", e.Name())
		}
	}
}

// The guard looks only at an instance a full look has armed: one with no tripwire, or not yet
// looked at, is the full look's.
func TestW23AnInstanceThatIsNotArmedIsNotGuarded(t *testing.T) {
	w := newWorld(t)
	w.lightning(w.argv(), uid)
	w.armedFiles()
	w.writeLog(base)
	w.over(trip) // over the line, but no full look has armed it yet
	if err := w.guard(base.Add(GuardInterval)); err != nil {
		t.Fatal(err)
	}
	if len(w.signals.sent) != 0 {
		t.Fatalf("signals %v for an instance no look had armed", w.signals.sent)
	}
}

// An instance that ended since the full look is no error of the guard: the full look forgets it.
func TestW23AnInstanceThatEndedIsNotAnError(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.over(trip)
	w.ends()
	if err := w.guard(base.Add(5*time.Second + GuardInterval)); err != nil {
		t.Fatalf("the guard failed on an instance that ended: %v", err)
	}
	if len(w.signals.sent) != 0 {
		t.Fatalf("signals %v for a process that was gone", w.signals.sent)
	}
}

// W21 holds for both looks: a process trips once, whichever look sees the line.
func TestW23AProcessTripsOnceForTheGuardAndTheFullLook(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	if err := w.guard(base.Add(5*time.Second + GuardInterval)); err != nil {
		t.Fatal(err)
	}
	sent := len(w.signals.sent)
	if sent == 0 {
		t.Fatal("the guard did not trip")
	}
	w.lightning(w.argv(), uid) // the same run (pid and start time) is there again for the next looks
	if err := w.guard(base.Add(7 * time.Second)); err != nil {
		t.Fatal(err)
	}
	w.tick(base.Add(20 * time.Second))
	if len(w.signals.sent) != sent {
		t.Fatalf("signals %v after the first trip's %d: it tripped again", w.signals.sent, sent)
	}
}

// A cgroup file that cannot be read of an instance that still runs is an error, never a
// process that ended (W15).
func TestW23AnUnreadableCgroupOfALiveInstanceIsAnError(t *testing.T) {
	w := newWorld(t)
	w.armed()
	delete(w.cgroup, scopePath+"/memory.stat")
	if err := w.guard(base.Add(5*time.Second + GuardInterval)); err == nil {
		t.Fatal("no error")
	}
}
