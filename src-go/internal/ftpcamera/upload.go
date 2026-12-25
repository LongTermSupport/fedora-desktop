package ftpcamera

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// asyncTally is the per-session count of what the handler did (E57, E59-E63).
type asyncTally struct {
	mu                                                  sync.Mutex
	moved, skipped, errored, copied, copyErr, truncated int
	failed                                              []string
	// unsorted holds the files left for --sort by the interrupt, once each (E66).
	unsorted map[string]bool
}

func (t *asyncTally) add(field *int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	*field++
}

// sortOutcome is what sorting one arrival did (E62).
type sortOutcome int

const (
	sortMoved sortOutcome = iota
	sortUnsupported
	sortNoDate
	sortFailed
	sortDuplicate
	sortVanished
)

func (s *session) stamp() string { return s.c.env.Now().Format("15:04:05") }

// handle is the per-upload handler of the async modes (E59-E63, E66). Only a viewer that cannot
// start is an error: every other outcome is reported and counted. Once the session is
// stopping, an upload is counted as not sorted rather than handled (E66).
func (s *session) handle(ctx context.Context, u upload) error {
	c := s.c
	if s.inLibrary(u.path) {
		return nil
	}
	if stopping(ctx) {
		s.notSorted(u.path)
		return nil
	}
	name := filepath.Base(u.path)
	if n := c.link.arrived(name); int64(n) >= c.tun.repeat {
		c.warnWeakLink(fmt.Sprintf("%s has now arrived %d times — the camera is re-sending because no attempt has completed", name, n))
	}
	s.checkRate(name, u.xfer)
	there, err := isRegular(u.path)
	if err != nil {
		c.err.f("  [%s%s%s] %sfail%s  %s  (%v)\n", c.err.c, s.stamp(), c.err.n, c.err.r, c.err.n, name, err)
		s.tally.add(&s.tally.errored)
		return nil
	}
	if !there {
		return nil
	}
	return s.file(ctx, u.path, name)
}

// stopping is whether the session is being stopped: work begun after it is not reported.
func stopping(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

// inLibrary is whether path is under photos/ or videos/, which the handler leaves alone (E59).
func (s *session) inLibrary(path string) bool {
	rel := s.c.rel(path)
	return strings.HasPrefix(rel, photoDir+"/") || strings.HasPrefix(rel, videoDir+"/")
}

// notSorted records a completed upload the async handler did not get to (E66): only a file
// still in the upload root, and each file once however often it arrived.
func (s *session) notSorted(path string) {
	if !s.c.opts.async || s.inLibrary(path) {
		return
	}
	there, err := isRegular(path)
	if err != nil {
		s.c.err.f("note: %v, so it is counted as not sorted\n", err)
	} else if !there {
		return
	}
	s.tally.mu.Lock()
	defer s.tally.mu.Unlock()
	if s.tally.unsorted == nil {
		s.tally.unsorted = map[string]bool{}
	}
	s.tally.unsorted[path] = true
}

// file screens, sorts, shows and copies one arrival. An outcome the interrupt caused (a check
// or a move cut short) is not reported as the file's: the file is counted as not sorted (E66).
func (s *session) file(ctx context.Context, path, name string) error {
	c := s.c
	ts := s.stamp()
	v, why := completeness(ctx, c.env.Runner, c.onPath, path)
	if stopping(ctx) {
		s.notSorted(path)
		return nil
	}
	if !s.screen(v, why, path, name, ts) {
		return nil
	}
	sorted, outcome := s.sortOne(ctx, path)
	if outcome != sortMoved && stopping(ctx) {
		s.notSorted(path)
		return nil
	}
	if !s.sorted(outcome, sorted, name, ts) {
		return nil
	}
	if stopping(ctx) {
		s.unshipped(sorted)
		return nil
	}
	if c.opts.viewer != "" && viewerMatches(c.opts.viewer, sorted) {
		if err := s.show(ctx, sorted); err != nil {
			return err
		}
	}
	if c.opts.asyncCopy {
		s.copyOut(ctx, sorted)
	}
	return nil
}

// screen is the completeness gate of one arrival (E61): false keeps it out of the library. why
// is the reason a check that should have judged the file could not.
func (s *session) screen(v verdict, why error, path, name, ts string) bool {
	c := s.c
	switch v {
	case truncated:
		e := c.err
		e.f("  [%s%s%s] %spartial%s  %s  (truncated at %s bytes — NOT sorted; camera will retry)%s\n", e.c, ts, e.n, e.r, e.n, name, sizeText(path), checkFailure(why))
		s.tally.add(&s.tally.truncated)
		c.warnWeakLink(name + " arrived truncated — the data connection dropped mid-transfer")
		return false
	case unverifiable:
		o := c.out
		if why != nil {
			o.f("  [%s%s%s] %sunverified%s  %s  (the completeness check failed: %v)\n", o.c, ts, o.n, o.y, o.n, name, why)
			break
		}
		o.f("  [%s%s%s] %sunverified%s  %s  (no completeness check for this type)\n", o.c, ts, o.n, o.y, o.n, name)
	case complete:
	}
	return true
}

// sorted reports one arrival's sort and counts it (E62); true when it was moved.
func (s *session) sorted(outcome sortOutcome, sorted, name, ts string) bool {
	o, e := s.c.out, s.c.err
	switch outcome {
	case sortMoved:
		o.f("  [%s%s%s] %ssort%s  %s  → %s/\n", o.c, ts, o.n, o.g, o.n, name, filepath.Dir(s.c.rel(sorted)))
		s.tally.add(&s.tally.moved)
		return true
	case sortUnsupported:
		o.f("  [%s%s%s] %sskip%s  %s  (unsupported type, left in place)\n", o.c, ts, o.n, o.y, o.n, name)
		s.tally.add(&s.tally.skipped)
	case sortNoDate:
		o.f("  [%s%s%s] %sskip%s  %s  (no EXIF date, left in place)\n", o.c, ts, o.n, o.y, o.n, name)
		s.tally.add(&s.tally.skipped)
	case sortFailed:
		e.f("  [%s%s%s] %sfail%s  %s  (sort error, left in place)\n", e.c, ts, e.n, e.r, e.n, name)
		s.tally.add(&s.tally.errored)
	case sortDuplicate:
		o.f("  [%s%s%s] %sdup%s  %s  (already in the library — left in place)\n", o.c, ts, o.n, o.y, o.n, name)
		s.tally.add(&s.tally.skipped)
	case sortVanished:
	}
	return false
}

// checkRate raises the advisory for a large transfer that ran slowly (E59). The speed is the
// watch's: bytes over the time from the first write event to the close. A transfer whose start
// the watch did not see has no speed, and the run says so instead of guessing one.
func (s *session) checkRate(name string, x *transfer) {
	c := s.c
	if x == nil || x.bytes < c.tun.rateMin {
		return
	}
	if !x.measured {
		c.err.f("  note: %s: the watch did not see the transfer start, so its speed was not checked\n", name)
		return
	}
	if x.kbs < c.tun.slowKBS {
		c.warnWeakLink(fmt.Sprintf("transfer ran at %.1f KB/s (below %s KB/s)", x.kbs, c.tun.slowText))
	}
}

// sortOne files one arrival (E62): where it went, and what happened.
func (s *session) sortOne(ctx context.Context, path string) (string, sortOutcome) {
	c := s.c
	there, err := isRegular(path)
	if err != nil {
		c.err.f("ERROR: %v\n", err)
		return "", sortFailed
	}
	if !there {
		return "", sortVanished
	}
	class := classOf(path)
	if class == "" {
		return "", sortUnsupported
	}
	date, dateErr := c.exifDate(ctx, path, class)
	if dateErr != nil {
		c.noteDate(filepath.Base(path), dateErr)
	}
	switch {
	case date == "" && dateErr != nil:
		return "", sortFailed
	case date == "":
		return "", sortNoDate
	}
	dest := filepath.Join(c.upload, classDir(class), date, typeDir(extOf(path)))
	if err := c.moveAsRoot(ctx, path, dest); err != nil {
		if taken, ok := errors.AsType[*collision](err); ok && taken != nil && taken.identical {
			return "", sortDuplicate
		}
		if !stopping(ctx) {
			c.err.f("ERROR: %v\n", err)
		}
		return "", sortFailed
	}
	return filepath.Join(dest, filepath.Base(path)), sortMoved
}

// copyOut copies a sorted file into the mount and reports it (E63).
func (s *session) copyOut(ctx context.Context, sorted string) {
	c := s.c
	name := filepath.Base(sorted)
	err := s.copyIntoMount(ctx, sorted)
	if err != nil && stopping(ctx) {
		s.unshipped(sorted)
		return
	}
	ts := s.stamp()
	if err == nil {
		c.out.f("  [%s%s%s] %scopy%s  %s  → mount cache (VFS will upload)\n", c.out.c, ts, c.out.n, c.out.g, c.out.n, name)
		s.tally.add(&s.tally.copied)
		return
	}
	e := c.err
	e.f("  [%s%s%s] %scopy fail%s  %s  (rc=1; sorted locally, rerun ftp-camera --copy; with the mount down, --push)\n", e.c, ts, e.n, e.r, e.n, name)
	for line := range strings.SplitSeq(err.Error(), "\n") {
		e.f("    %s\n", line)
	}
	s.tally.add(&s.tally.copyErr)
	s.unshipped(sorted)
}

// unshipped lists a sorted file that did not reach the mount, for the summary (E57, E66).
func (s *session) unshipped(sorted string) {
	if !s.c.opts.asyncCopy {
		return
	}
	s.tally.mu.Lock()
	defer s.tally.mu.Unlock()
	s.tally.failed = append(s.tally.failed, sorted)
}

// copyIntoMount writes sorted into the mount under a temporary name, then renames it, so an
// interrupted copy never sits in the cache under the real name (E63).
func (s *session) copyIntoMount(ctx context.Context, sorted string) error {
	if _, err := s.c.env.Runner.Run(ctx, execx.Cmd{Name: findmntBin, Args: []string{"-T", s.mount, "-t", "fuse.rclone", "--noheadings"}}); err != nil {
		return fmt.Errorf("%s is no longer served by an rclone mount: %w", s.mount, err)
	}
	return writeThrough(sorted, strings.TrimSuffix(s.mount, "/")+"/"+filepath.Dir(s.c.rel(sorted)))
}

// writeThrough copies src into destDir (made if absent) under a temporary name and renames it into
// place.
func writeThrough(src, destDir string) error {
	sorted := src
	name := filepath.Base(sorted)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", destDir, err)
	}
	// A name of its own, created exclusively: a link planted at a fixed one would be followed.
	out, err := os.CreateTemp(destDir, ".ftp-camera.tmp.*."+name)
	if err != nil {
		return fmt.Errorf("create a temporary in %s: %w", destDir, err)
	}
	tmp := out.Name()
	if err := copyFile(sorted, out); err != nil {
		return errors.Join(err, removeIfThere(tmp))
	}
	if err := os.Rename(tmp, destDir+"/"+name); err != nil {
		return errors.Join(fmt.Errorf("rename into place: %w", err), removeIfThere(tmp))
	}
	return nil
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

// copyFile copies src's bytes into out, which it closes. The mode is the mount's: a cloud mount
// holds neither ownership nor permission bits.
func copyFile(src string, out *os.File) error {
	in, err := os.Open(src)
	if err != nil {
		return errors.Join(fmt.Errorf("open %s: %w", src, err), out.Close())
	}
	defer closeQuietly(in)
	if _, err := io.Copy(out, in); err != nil {
		return errors.Join(fmt.Errorf("copy to %s: %w", out.Name(), err), out.Close())
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("finish %s: %w", out.Name(), err)
	}
	return nil
}

// viewerMatches is whether a file is of the viewer's class (E54).
func viewerMatches(class, path string) bool {
	switch ext := strings.ToLower(extOf(path)); class {
	case viewRAW:
		return ext == extARW
	case viewJPG:
		return ext == extJPG || ext == extJPEG
	}
	return false
}

// view is the default-mode viewer's handler: a completed upload of the class is shown (E53).
func (s *session) view(ctx context.Context, u upload) error {
	if stopping(ctx) || !viewerMatches(s.c.opts.viewer, u.path) {
		return nil
	}
	return s.show(ctx, u.path)
}

// show opens path in geeqie, detached, routed to the running window (E54).
func (s *session) show(ctx context.Context, path string) error {
	c := s.c
	c.out.f("  [%s%s%s] %sview%s  %s  → geeqie\n", c.out.c, s.stamp(), c.out.n, c.out.g, c.out.n, filepath.Base(path))
	// setsid -f returns while geeqie runs on with its streams, so they are /dev/null: anything
	// else is a pipe geeqie holds open, and the run would fail on it after its WaitDelay.
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("geeqie could not be started: open %s: %w", os.DevNull, err)
	}
	_, err = c.env.Runner.Run(ctx, execx.Cmd{
		Name: "setsid", Args: []string{"-f", "geeqie", "--file=" + path},
		Env: []string{"GQ_NEW_INSTANCE="}, Stdout: null, Stderr: null,
	})
	if closeErr := null.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("close %s: %w", os.DevNull, closeErr)
	}
	if err != nil {
		return fmt.Errorf("geeqie could not be started: %w", err)
	}
	return nil
}
