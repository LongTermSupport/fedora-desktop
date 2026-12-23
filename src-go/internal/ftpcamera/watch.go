package ftpcamera

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/duration"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// watchFlags are the upload tree's watch: every create, write, close and rename in the tree,
// one line each as "<epoch seconds>|<events>|<path>". Writes are watched, and opens are not:
// the tool's own reads (the completeness check, the copy, the viewer) open files and never
// write them, so they cannot make a finished upload look unfinished.
var watchFlags = []string{
	"-m", "-r", "-q", "-e", "create,modify,close_write,moved_to",
	"--format", "%T|%e|%w%f", "--timefmt", "%s",
}

// eventQueue is how many watch lines may wait for the loop.
const eventQueue = 4096

// watchArgs is the watch's argv: the flags, the library left unwatched (a watch on every
// directory of a large library costs the user's watch limit for events nothing reads), the tree.
func watchArgs(upload string) []string {
	skip := "^" + regexp.QuoteMeta(upload) + "/(" + photoDir + "|" + videoDir + ")($|/)"
	return append(append([]string{}, watchFlags...), "--exclude", skip, upload)
}

// parseEvent reads one line of the watch's output; ok is false for a line that is not a file
// event this session acts on (a directory, an event it did not ask for).
func parseEvent(line string) (fsEvent, bool) {
	parts := strings.SplitN(line, "|", 3)
	if len(parts) != 3 || parts[2] == "" || strings.Contains(parts[1], "ISDIR") {
		return fsEvent{}, false
	}
	secs, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return fsEvent{}, false
	}
	ev := fsEvent{name: parts[2], at: time.Unix(secs, 0), label: parts[1]}
	switch {
	case strings.Contains(parts[1], "CLOSE_WRITE"):
		ev.kind = evClose
	case strings.Contains(parts[1], "MOVED_TO"):
		ev.kind = evMoved
	case strings.Contains(parts[1], "CREATE"):
		ev.kind = evCreate
	case strings.Contains(parts[1], "MODIFY"):
		ev.kind = evModify
	default:
		return fsEvent{}, false
	}
	return ev, true
}

// transfer is what is known of a finished upload's size and speed, for the weak-link check.
// measured is false when the watch did not see the transfer start, so there is no speed.
type transfer struct {
	bytes    int64
	kbs      float64
	measured bool
}

// watchSource reports an upload once the upload tree says it is finished: closed, and
// untouched for the settle window (issues 721 and 722). It does not read the vsftpd log, so a
// rotated log cannot hide an upload.
type watchSource struct{ s *session }

func (w watchSource) run(bg context.Context, emit func(upload)) error {
	c := w.s.c
	ctx, stop := context.WithCancel(bg)
	defer stop()
	pr, pw := io.Pipe()
	ran := make(chan error, 1)
	go func() {
		_, err := c.env.Runner.Run(ctx, execx.Cmd{
			Name: "inotifywait", Args: watchArgs(c.upload),
			Stdout: pw, Stderr: c.err.w,
		})
		pw.CloseWithError(io.EOF)
		ran <- err
	}()
	// Buffered so the reader of the watch's pipe does not stall while the loop sleeps out a
	// window; inotify itself queues no more than its own limit (16384 by default) in the kernel.
	events := make(chan fsEvent, eventQueue)
	go func() {
		defer close(events)
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			ev, ok := parseEvent(sc.Text())
			if !ok {
				continue
			}
			select {
			case events <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	window, err := duration.Times(int(c.tun.stableSecs), time.Second)
	if err != nil {
		stop()
		closeErr := pr.Close()
		<-ran
		return errors.Join(fmt.Errorf("UPLOAD_STABLE_SECS %d: %w", c.tun.stableSecs, err), closeErr)
	}
	w.loop(ctx, events, window, emit)
	stop()
	// With no reader left, the watch would stay blocked writing its next line and never end.
	if err := pr.Close(); err != nil {
		return err
	}
	err = <-ran
	if bg.Err() != nil {
		return nil
	}
	return err
}

// loop takes the watch's events and reports each upload when it settles. When the watch ends,
// the uploads it had seen closed are still settled and reported.
func (w watchSource) loop(ctx context.Context, events <-chan fsEvent, window time.Duration, emit func(upload)) {
	c := w.s.c
	st := newSettler(window)
	for open := true; ; {
		// Lines the watch printed while this loop slept are applied, by their own stamps, before
		// any file is judged ready: a resend that came inside the window must restart it.
		if open {
			open = w.pending(st, events, emit)
		}
		now := c.env.Now()
		w.report(st.ready(now), emit)
		d, waiting := st.wait(now)
		if !open && !waiting {
			return
		}
		got := gotNothing
		var ev fsEvent
		if open {
			ev, got = takeEvent(ctx, events, waiting)
		}
		switch got {
		case gotEvent:
			w.apply(st, ev, emit)
		case gotEnd:
			open = false
		case gotCancelled:
			w.finish(st, events, emit)
			return
		case gotNothing:
			if err := c.env.Sleep(ctx, d); err != nil {
				w.finish(st, events, emit)
				return
			}
		}
	}
}

// taken is what takeEvent found.
type taken int

const (
	gotNothing   taken = iota // no event is waiting and an upload is due soon
	gotEvent                  // an event
	gotEnd                    // the watch ended
	gotCancelled              // the session is stopping
)

// finish is the end of a stopped session: the lines already read are applied, and what has
// closed but not yet settled is handed on, so the summary counts it as not sorted.
func (w watchSource) finish(st *settler, events <-chan fsEvent, emit func(upload)) {
	w.pending(st, events, emit)
	w.report(st.drain(), emit)
}

// pending applies every event already read, without waiting; open is false once the watch has
// ended and nothing is left in the queue.
func (w watchSource) pending(st *settler, events <-chan fsEvent, emit func(upload)) (open bool) {
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return false
			}
			w.apply(st, ev, emit)
		default:
			return true
		}
	}
}

// takeEvent reads the next event. While an upload is waiting to settle it never blocks, so
// the caller can sleep until that upload is due; with none waiting it blocks for an event.
func takeEvent(ctx context.Context, events <-chan fsEvent, waiting bool) (fsEvent, taken) {
	if waiting {
		select {
		case ev, ok := <-events:
			return ev, eventOrEnd(ok)
		default:
			return fsEvent{}, gotNothing
		}
	}
	select {
	case ev, ok := <-events:
		return ev, eventOrEnd(ok)
	case <-ctx.Done():
		return fsEvent{}, gotCancelled
	}
}

func eventOrEnd(ok bool) taken {
	if ok {
		return gotEvent
	}
	return gotEnd
}

// apply takes one event in: first the uploads that had been quiet until its time are reported,
// then the event counts. The library is the tool's own output and is not watched for uploads.
func (w watchSource) apply(st *settler, ev fsEvent, emit func(upload)) {
	w.report(st.ready(ev.at), emit)
	if w.s.inLibrary(ev.name) {
		return
	}
	if !w.s.c.opts.async && (ev.kind == evClose || ev.kind == evMoved) {
		o := w.s.c.out
		o.f("  [%s%s%s] %s  %s\n", o.c, ev.at.In(w.s.c.env.Now().Location()).Format("15:04:05"), o.n, ev.label, ev.name)
	}
	st.event(ev)
}

// report hands each settled upload on, with its size and speed.
func (w watchSource) report(done []settled, emit func(upload)) {
	for _, a := range done {
		u := upload{path: a.name}
		info, err := os.Stat(a.name)
		switch {
		case err == nil:
			kbs, ok := a.rate(info.Size())
			u.xfer = &transfer{bytes: info.Size(), kbs: kbs, measured: ok}
		case !fsx.Absent(err):
			// Gone is the handler's to skip; a file that could not be looked at is said here, and
			// handed on with no speed.
			w.s.c.err.f("  note: %s: its size could not be read, so its speed was not checked (%v)\n", filepath.Base(a.name), err)
		}
		emit(u)
	}
}
