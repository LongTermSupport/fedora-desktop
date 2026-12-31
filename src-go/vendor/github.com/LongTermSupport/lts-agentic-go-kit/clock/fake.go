package clock

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrAmbiguousDue is AwaitDue's and Armed's refusal of a due two waiters share: neither names one
// timer, so a test waits on a distinct due or on the effect instead.
var ErrAmbiguousDue = errors.New("clock: more than one waiter is due at that instant")

// Fake is a clock that moves only when a test moves it. Its waiters are due on its monotonic
// reading, as the runtime's timers are: Advance fires what falls due, in due order (ties in the
// order armed), each with the clock standing at its own due time, on the caller's goroutine;
// Suspend fires nothing.
type Fake struct {
	mu      sync.Mutex
	boot    time.Duration
	mono    time.Duration
	wall    int64
	seq     uint64
	waiters []*waiter
	// changed is closed and replaced whenever the waiters change, for AwaitDue.
	changed chan struct{}
	// events is a ring of the last traceCap things that happened to the fake; seen is how many
	// have happened in all.
	events [traceCap]event
	seen   uint64
}

// traceCap is how many events the fake remembers, so a long test holds a fixed amount.
const traceCap = 256

type eventKind uint8

const (
	eventArmed eventKind = iota
	eventCancelled
	eventFired
	eventAdvance
	eventSuspend
	eventWallStep
)

// event is one thing that happened to the fake. due is the waiter's due time for an arm, a cancel
// and a fire; for the others it is the amount moved. mono is the fake's reading when it happened.
type event struct {
	kind eventKind
	due  time.Duration
	mono time.Duration
	d    time.Duration // an arm's distance from mono
	at   string        // where the timer was armed, for an arm, a cancel and a fire
	fn   string        // the function that armed it, its full name
	ms   int64         // a wall step
}

type waiter struct {
	due  time.Duration
	seq  uint64
	fire func()
	at   string // where it was armed: the first caller outside this package
	fn   string // the function that armed it, that caller's full name
}

// NewFake is a fake standing at boot (boot and mono alike) and wallMS.
func NewFake(boot time.Duration, wallMS int64) *Fake {
	return &Fake{boot: boot, mono: boot, wall: wallMS, changed: make(chan struct{})}
}

// Boot is the fake's boot-time reading.
func (f *Fake) Boot() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.boot
}

// Mono is the fake's monotonic reading.
func (f *Fake) Mono() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mono
}

// WallMS is the fake's wall clock.
func (f *Fake) WallMS() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wall
}

// Sleep waits until the fake has advanced d, or returns the context's error.
func (f *Fake) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	woke := make(chan struct{})
	stop := f.AfterFunc(d, func() { close(woke) })
	select {
	case <-woke:
		return nil
	case <-ctx.Done():
		stop()
		return ctx.Err()
	}
}

// AfterFunc calls fn once the fake has advanced d.
func (f *Fake) AfterFunc(d time.Duration, fn func()) func() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	at, by := armedAt()
	w := &waiter{due: f.mono + d, seq: f.seq, fire: fn, at: at, fn: by}
	f.waiters = append(f.waiters, w)
	f.record(event{kind: eventArmed, due: w.due, mono: f.mono, d: d, at: at, fn: by})
	f.signal()
	return func() bool { return f.disarm(w) }
}

// Hold is a channel that receives the fake's wall time once it has advanced d.
func (f *Fake) Hold(d time.Duration) (<-chan time.Time, func() bool) {
	c := make(chan time.Time, 1)
	stop := f.AfterFunc(d, func() { c <- time.UnixMilli(f.WallMS()) })
	return c, stop
}

// Waiters is how many sleeps, timers and holds are armed: for the fake's own tests and a test
// whose claim is that nothing at all is armed, never to name one timer.
func (f *Fake) Waiters() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.waiters)
}

// AwaitDue returns once a waiter due d from the fake's present reading is armed, or with the
// context's error: a test waits on the timer it means before it advances, never on time, and
// never on a count of waiters, which a timer it did not mean can make.
// A due two waiters share is refused (ErrAmbiguousDue), naming where each was armed.
// It sees only the waiters armed when it looks, so a timer stopped before then is missed:
// AwaitDueSince answers for a timer armed since a mark, stopped or not.
func (f *Fake) AwaitDue(ctx context.Context, d time.Duration) error {
	return f.await(ctx, d, "")
}

// AwaitDueFrom is AwaitDue for the waiter due d that the function fn armed: its name, or its
// name's end after a dot ("firstRequest", "(*Server).firstRequest"; a closure is
// "firstRequest.func1"). Where two limits of the code under test have one value, the timers
// they arm one after the other are due the same time from the instant each is armed, and
// AwaitDue can be answered by the one the test does not mean; the function
// that arms a timer names it. Two waiters of fn due d are refused (ErrAmbiguousDue).
func (f *Fake) AwaitDueFrom(ctx context.Context, d time.Duration, fn string) error {
	return f.await(ctx, d, fn)
}

// await waits for one waiter due d, armed in fn when fn is not empty.
func (f *Fake) await(ctx context.Context, d time.Duration, fn string) error {
	for {
		f.mu.Lock()
		armed, err := f.dueLocked(d, fn)
		changed := f.changed
		f.mu.Unlock()
		if armed || err != nil {
			return err
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ErrMarkLost is AwaitDueSince's answer when more events have happened since its mark than the
// fake remembers: it cannot say whether a timer was armed since.
var ErrMarkLost = errors.New("clock: the mark is not among the events the fake remembers")

// Mark is how many events the fake has seen, the point AwaitDueSince counts arms from.
func (f *Fake) Mark() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.seen
}

// AwaitDueSince returns once a waiter was armed after mark with distance d from its own arming
// instant, in the function fn when fn is not empty, whether the waiter is still armed or not: it
// is for a timer that the code under test may stop in the step that arms it, which AwaitDue can
// miss. It answers from the fake's remembered events, so it returns ErrMarkLost when more events
// than the fake remembers have happened since mark. It never refuses two arms, so a caller names
// the function that arms the timer it means, or another's arm answers for it.
func (f *Fake) AwaitDueSince(ctx context.Context, mark uint64, d time.Duration, fn string) error {
	for {
		f.mu.Lock()
		armed, err := f.armedSinceLocked(mark, d, fn)
		changed := f.changed
		f.mu.Unlock()
		if armed || err != nil {
			return err
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// armedSinceLocked is whether an arm of distance d, by fn when fn is not empty, is among the events
// since mark, and ErrMarkLost when an event since mark is not held; the caller holds mu.
func (f *Fake) armedSinceLocked(mark uint64, d time.Duration, fn string) (bool, error) {
	if mark > f.seen || f.seen-mark > traceCap {
		return false, ErrMarkLost
	}
	for i := mark; i < f.seen; i++ {
		e := f.events[i%traceCap]
		if e.kind == eventArmed && e.d == d && (fn == "" || strings.HasSuffix(e.fn, "."+fn)) {
			return true, nil
		}
	}
	return false, nil
}

// Armed is whether a waiter due d from the fake's present reading is armed now: AwaitDue's
// question asked without waiting, so a test names the timer it means rather than counting. A
// due two waiters share is refused as AwaitDue refuses it.
func (f *Fake) Armed(d time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dueLocked(d, "")
}

// armedAt is the file and line of the first caller outside this package (its own tests
// included), which is where a test or the code under test armed a waiter, and that caller's
// function.
func armedAt() (string, string) {
	pcs := make([]uintptr, 16)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	for {
		fr, more := frames.Next()
		if !strings.HasPrefix(fr.Function, thisPackage+".") {
			return filepath.Base(fr.File) + ":" + strconv.Itoa(fr.Line), fr.Function
		}
		if !more {
			return "unknown", ""
		}
	}
}

// thisPackage is the import path the fake's own frames carry.
var thisPackage = func() string {
	pc, _, _, _ := runtime.Caller(0)
	name := runtime.FuncForPC(pc).Name()
	slash := strings.LastIndex(name, "/")
	return name[:slash+strings.Index(name[slash:], ".")]
}()

// Advance moves boot, mono and wall by d, firing each waiter that falls due on the way.
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	end := f.mono + d
	f.record(event{kind: eventAdvance, due: d, mono: f.mono})
	f.mu.Unlock()
	for {
		f.mu.Lock()
		w := f.next(end)
		if w == nil {
			f.move(end - f.mono)
			f.mu.Unlock()
			return
		}
		f.move(w.due - f.mono)
		f.remove(w)
		f.record(event{kind: eventFired, due: w.due, mono: f.mono, at: w.at, fn: w.fn})
		f.mu.Unlock()
		w.fire()
	}
}

// Suspend moves boot and wall by d but not mono, as a suspended machine does; nothing fires.
func (f *Fake) Suspend(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(event{kind: eventSuspend, due: d, mono: f.mono})
	f.boot += d
	f.wall += d.Milliseconds()
}

// StepWall moves the wall clock alone by ms, as a clock step does.
func (f *Fake) StepWall(ms int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(event{kind: eventWallStep, mono: f.mono, ms: ms})
	f.wall += ms
}

// dueLocked is whether one waiter is due d from now, armed in fn when fn is not empty, and the
// refusal when more than one is; the caller holds mu.
func (f *Fake) dueLocked(d time.Duration, fn string) (bool, error) {
	due := f.mono + d
	var at []string
	for _, w := range f.waiters {
		if w.due == due && (fn == "" || strings.HasSuffix(w.fn, "."+fn)) {
			at = append(at, w.at)
		}
	}
	if len(at) > 1 {
		return false, fmt.Errorf("%w: %d due %v from now, armed at %s", ErrAmbiguousDue, len(at), d, strings.Join(at, " and "))
	}
	return len(at) == 1, nil
}

// move advances every reading by d; the caller holds mu.
func (f *Fake) move(d time.Duration) {
	f.boot += d
	f.mono += d
	f.wall += d.Milliseconds()
}

// next is the earliest waiter due by end, nil when none is; the caller holds mu.
func (f *Fake) next(end time.Duration) *waiter {
	var first *waiter
	for _, w := range f.waiters {
		if w.due <= end && (first == nil || w.due < first.due || w.due == first.due && w.seq < first.seq) {
			first = w
		}
	}
	return first
}

func (f *Fake) disarm(w *waiter) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.remove(w) {
		return false
	}
	f.record(event{kind: eventCancelled, due: w.due, mono: f.mono, at: w.at, fn: w.fn})
	return true
}

// record remembers e, and forgets the oldest event when traceCap are held; the caller holds mu.
func (f *Fake) record(e event) {
	f.events[f.seen%traceCap] = e
	f.seen++
}

// Trace is the last n things that happened to the fake, oldest first, one line each: each timer
// armed (its due time and where it was armed), cancelled or fired (its due time and where it was
// armed, which tells two timers at one due apart), and each move of the clock, in the
// order the fake saw them under its own lock. A test that failed waiting for a timer prints it to show
// the order in which the code under test and the test armed, fired and moved. The fake remembers the
// last 256, so a long test holds a fixed amount; fewer than n come back when fewer happened.
func (f *Fake) Trace(n int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	n = int(min(uint64(max(n, 0)), f.seen, traceCap))
	lines := make([]string, 0, n)
	for i := f.seen - uint64(n); i < f.seen; i++ {
		lines = append(lines, f.events[i%traceCap].String())
	}
	return lines
}

func (e event) String() string {
	switch e.kind {
	case eventArmed:
		return fmt.Sprintf("armed due %v (in %v) at %s, the fake at %v", e.due, e.d, e.at, e.mono)
	case eventCancelled:
		return fmt.Sprintf("cancelled due %v (armed at %s), the fake at %v", e.due, e.at, e.mono)
	case eventFired:
		return fmt.Sprintf("fired due %v (armed at %s), the fake at %v", e.due, e.at, e.mono)
	case eventAdvance:
		return fmt.Sprintf("advance by %v from %v", e.due, e.mono)
	case eventSuspend:
		return fmt.Sprintf("suspend by %v, the fake at %v", e.due, e.mono)
	case eventWallStep:
	}

	return fmt.Sprintf("wall step by %dms, the fake at %v", e.ms, e.mono)
}

// remove takes w from the armed waiters, false when it was not armed; the caller holds mu.
func (f *Fake) remove(w *waiter) bool {
	i := slices.Index(f.waiters, w)
	if i < 0 {
		return false
	}
	f.waiters = slices.Delete(f.waiters, i, i+1)
	f.signal()
	return true
}

func (f *Fake) signal() {
	close(f.changed)
	f.changed = make(chan struct{})
}
