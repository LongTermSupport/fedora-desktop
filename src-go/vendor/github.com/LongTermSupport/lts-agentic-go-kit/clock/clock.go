// Package clock is the one seam for reading and waiting on time. It offers three readings:
// boot time (CLOCK_BOOTTIME, which counts time the machine spends suspended) for deadlines
// and backoff, monotonic time (CLOCK_MONOTONIC, which does not count suspended time) which
// together with boot time reveals how long a suspend lasted, and wall time in milliseconds for
// anything compared with another party's timestamp. Its waits (Sleep, AfterFunc, Hold) run on
// the runtime's timers, which do not advance while the machine is suspended. System is the
// real clock; code that takes a Clock is driven by Fake in tests.
//
// Clock's methods have the shapes of the standard library's timers, so a caller's own narrower
// interface is met structurally. Fake moves only when told, and a test waits on the waiter it
// means, by when it is due (AwaitDue), never on time and never on a count of waiters.
package clock

import (
	"context"
	"time"

	"golang.org/x/sys/unix"
)

// Clock is what a program reads and waits on.
type Clock interface {
	// Boot is CLOCK_BOOTTIME since boot, counting suspended time: deadlines and backoff.
	Boot() time.Duration
	// Mono is CLOCK_MONOTONIC, which stops while the machine is suspended: boot minus mono is
	// how long it has been suspended.
	Mono() time.Duration
	// WallMS is the wall clock in milliseconds: anything compared with another party's timestamp.
	WallMS() int64
	// Sleep waits d, or returns the context's error when it ends first.
	Sleep(ctx context.Context, d time.Duration) error
	// AfterFunc calls f once after d; stop disarms it, true when it had not fired.
	AfterFunc(d time.Duration, f func()) (stop func() bool)
	// Hold is a channel that receives once after d, and its stop, as time.NewTimer's.
	Hold(d time.Duration) (<-chan time.Time, func() bool)
}

// System is the machine's clock.
func System() Clock { return system{} }

type system struct{}

func (system) Boot() time.Duration { return read(unix.CLOCK_BOOTTIME) }

func (system) Mono() time.Duration { return read(unix.CLOCK_MONOTONIC) }

func (system) WallMS() int64 { return time.Now().UnixMilli() }

// read is one clock's reading; clock_gettime of these clocks cannot fail on Linux, so a
// failure is a broken kernel and panics rather than reading as time zero.
func read(id int32) time.Duration {
	var ts unix.Timespec
	if err := unix.ClockGettime(id, &ts); err != nil {
		panic("clock: clock_gettime: " + err.Error())
	}
	return time.Duration(ts.Nano())
}

func (system) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (system) AfterFunc(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop }

func (system) Hold(d time.Duration) (<-chan time.Time, func() bool) {
	t := time.NewTimer(d)
	return t.C, t.Stop
}

type boundKey struct{}

// WithBound is ctx carrying at, the boot-clock reading by which its caller must be answered, for
// a callee that would otherwise wait past it: a context ended through AfterFunc has no
// Deadline to read. A bound already carried that is earlier is kept.
func WithBound(ctx context.Context, at time.Duration) context.Context {
	if outer, ok := Bound(ctx); ok && outer <= at {
		return ctx
	}
	return context.WithValue(ctx, boundKey{}, at)
}

// Bound is the bound ctx carries, if any.
func Bound(ctx context.Context) (time.Duration, bool) {
	at, ok := ctx.Value(boundKey{}).(time.Duration)
	return at, ok
}
