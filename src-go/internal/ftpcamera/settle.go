package ftpcamera

import (
	"sort"
	"time"
)

// eventKind is what the upload tree's watch reported about one file.
type eventKind int

const (
	evCreate eventKind = iota
	evModify
	evClose // a writer closed the file
	evMoved // the file arrived whole by a rename into the tree
)

// fsEvent is one watch event: the file's path under the upload tree and when it was seen.
type fsEvent struct {
	kind eventKind
	name string
	at   time.Time
	// label is the watch's own name for the events, as printed in the default mode.
	label string
}

// settler decides when a file the camera sent is finished (issue 722). A writer's close is not
// proof: a transfer the link cut closes the file too, and a resend of the same name reopens it
// with a truncation, which shows as a modify and no create. So a file is ready only once it has
// been closed and nothing has touched it for the window; any later create or modify of the same
// name starts the wait again.
// The watch stamps events in whole seconds, rounded down, so a file can be judged quiet up to
// a second before the window has truly passed; at a window of ten seconds that is harmless.
type settler struct {
	window time.Duration
	files  map[string]*fileState
}

// fileState is what the watch has seen of one name since it was last ready.
type fileState struct {
	started time.Time // the first create or modify; zero when the watch did not see it
	last    time.Time
	closed  bool
}

// settled is a file that is ready: when its transfer began and when it closed.
type settled struct {
	name    string
	started time.Time
	closed  time.Time
}

func newSettler(window time.Duration) *settler {
	return &settler{window: window, files: map[string]*fileState{}}
}

// event takes one watch event into account.
func (s *settler) event(ev fsEvent) {
	f := s.files[ev.name]
	if f == nil {
		f = &fileState{}
		s.files[ev.name] = f
	}
	f.last = ev.at
	switch ev.kind {
	case evCreate, evModify:
		if f.closed || f.started.IsZero() {
			f.started = ev.at
		}
		f.closed = false
	case evClose, evMoved:
		f.closed = true
	}
}

// ready returns, oldest first (by name for the same second), the files closed and untouched for the window, and forgets them.
func (s *settler) ready(now time.Time) []settled {
	return s.take(func(f *fileState, now time.Time) bool { return f.closed && now.Sub(f.last) >= s.window }, now)
}

// take removes and returns the files that match, ordered.
func (s *settler) take(match func(*fileState, time.Time) bool, now time.Time) []settled {
	var out []settled
	for name, f := range s.files {
		if match(f, now) {
			out = append(out, settled{name: name, started: f.started, closed: f.last})
			delete(s.files, name)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].closed.Equal(out[j].closed) {
			return out[i].closed.Before(out[j].closed)
		}
		return out[i].name < out[j].name
	})
	return out
}

// drain returns the closed files whatever their quiet time, and forgets them: what a stopping
// session still owes the library.
func (s *settler) drain() []settled {
	return s.take(func(f *fileState, _ time.Time) bool { return f.closed }, time.Time{})
}

// wait is the time until the next closed file is ready; false when none is closed. A file still
// being written sets no deadline: its next event does.
func (s *settler) wait(now time.Time) (time.Duration, bool) {
	var next time.Duration
	found := false
	for _, f := range s.files {
		if !f.closed {
			continue
		}
		d := s.window - now.Sub(f.last)
		if d < 0 {
			d = 0
		}
		if !found || d < next {
			next, found = d, true
		}
	}
	return next, found
}

// rate is the transfer's speed in KB/s, bytes over the time from its first create or modify
// event to its close. ok is false when the watch did not see the start, or no time passed.
func (a settled) rate(size int64) (float64, bool) {
	secs := a.closed.Sub(a.started).Seconds()
	if a.started.IsZero() || secs <= 0 {
		return 0, false
	}
	return float64(size) / 1024 / secs, true
}
