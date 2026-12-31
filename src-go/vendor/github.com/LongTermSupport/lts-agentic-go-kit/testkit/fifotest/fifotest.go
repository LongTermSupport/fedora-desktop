// Package fifotest plants a named pipe for a test that proves code skips or refuses one,
// without the test hanging when the code regresses and opens it.
package fifotest

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// pollInterval is how often the writer retries while no reader has the pipe open: a write-end
// open that does not wait (O_NONBLOCK) fails with ENXIO until one has.
const pollInterval = time.Millisecond

// Plant makes a named pipe at path and returns a probe that says whether anything opened it
// for reading during the test. A goroutine opens the write end as soon as a reader has the pipe
// open and closes it again, then waits for the next, so code that opens the pipe, however many
// times, reads end of file at once: a regression fails the test's assertions instead of blocking
// for ever. The cleanup releases the goroutine. The goroutine looks every millisecond, so code
// that opens the pipe without blocking and closes it again inside that interval can go unseen;
// an open that blocks is always seen.
func Plant(tb testing.TB, path string) func() bool {
	tb.Helper()
	failOn(tb, "mkfifo "+path, syscall.Mkfifo(path, 0o600))
	root, err := os.OpenRoot(filepath.Dir(path))
	failOn(tb, "opening the directory of "+path, err)
	name := filepath.Base(path)
	var hit atomic.Bool
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- serve(root, name, release, &hit) }()
	tb.Cleanup(func() {
		close(release)
		r, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			report(tb, "releasing the writer of "+path, err)
			report(tb, "closing the directory of "+path, root.Close())
			return
		}
		report(tb, "writer of "+path, <-done)
		report(tb, "closing "+path, r.Close())
		report(tb, "closing the directory of "+path, root.Close())
	})
	return hit.Load
}

// failOn ends the test, naming what failed, when err is not nil.
func failOn(tb testing.TB, what string, err error) {
	tb.Helper()
	if err != nil {
		tb.Fatalf("%s: %v", what, err)
	}
}

// report fails the test, naming what failed, when err is not nil, and lets it run on.
func report(tb testing.TB, what string, err error) {
	tb.Helper()
	if err != nil {
		tb.Errorf("%s: %v", what, err)
	}
}

// serve opens and closes the write end of the pipe each time a reader has it open, noting the
// visit in hit, until release is closed.
func serve(root *os.Root, name string, release <-chan struct{}, hit *atomic.Bool) error {
	for {
		w, err := root.OpenFile(name, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if errors.Is(err, syscall.ENXIO) {
			select {
			case <-release:
				return nil
			case <-time.After(pollInterval):
				continue
			}
		}
		if err != nil {
			return err
		}
		select {
		case <-release:
			return w.Close()
		default:
			hit.Store(true)
		}
		if err := w.Close(); err != nil {
			return err
		}
	}
}
