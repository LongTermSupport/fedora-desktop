package watch

import (
	"context"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/tripwire"
)

// GuardInterval is how often an armed instance's memory is looked at between full looks (W23).
const GuardInterval = time.Second

// armedScope is what a full look learned of an armed instance, for the guard: its log and its
// tripwire as that look read them.
type armedScope struct {
	logPath string
	tw      tripwire.Tripwire
}

// Guard is the cheap look between two full ones (W23): the tripwire of each instance a full look
// has armed and that has not tripped, and nothing else, so it can run every GuardInterval where
// a full look, which reads every process of the machine, runs every Interval. It is the
// tripwire's own look (W15-W21): the limits kept, the scope's memory read, and on the line the
// capture and the stop. One that ended since the full look is left to it, but a scope that cannot
// be read of a process that still runs is an error.
func (w *Watcher) Guard(ctx context.Context, now time.Time) error {
	for p, in := range w.seen {
		if in.armed == nil || in.tripped || !w.stillRuns(p) {
			continue
		}
		if err := w.tripwire(ctx, p, in, in.armed.logPath, in.armed.tw, now); err != nil {
			if !w.stillRuns(p) {
				continue // it ended between the look at it and the read of its scope
			}
			return err
		}
	}
	return nil
}

// stillRuns is whether p is still the process the full look saw: its pid exists and has the same
// start time. A /proc that cannot be read says it does, so the guard errs toward looking.
func (w *Watcher) stillRuns(p process) bool {
	fields, err := w.stat(p.pid + "/stat")
	if gone(err) {
		return false
	}
	return err != nil || fields.start == p.start
}
