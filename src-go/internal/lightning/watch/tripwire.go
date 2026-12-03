package watch

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

const (
	// TripwireName is a team's tripwire file, in its instance's folder (<Instances>/<team>/);
	// agent-bus-lightning apply writes it from the team's lightning_tripwire key.
	TripwireName = "lightning-tripwire.conf"
	// MinMargin is the least a tripwire's limit may sit above its trip line: a runaway grows
	// about 2.7 GB a minute (Plan 00268), and MemoryHigh at the line slows it while the capture
	// is read and the core written; a limit closer than this risks the kernel's kill, which
	// leaves no core, coming first.
	MinMargin = 1 << 30
	// LogTail is how much of the end of Lightning's log a capture keeps.
	LogTail = 1 << 20
	// PauseStep is one wait of the stop and the core's lookup.
	PauseStep = time.Second

	// graceSteps is how long a process may neither end nor start dumping its core after
	// SIGABRT before it is killed: a busy event loop, or a crash handler of its own, stalls.
	graceSteps = 15
	// dumpSteps is how long the kernel may write a core: a few GB through systemd-coredump.
	dumpSteps = 600
	// killSteps is how long a SIGKILLed process may take to go.
	killSteps = 30
	// coredumpSteps is how long systemd-coredump may take to list the core.
	coredumpSteps = 60
	// toolBound is the longest a command of the capture (coredumpctl, flatpak, notify-send)
	// may take.
	toolBound = 30 * time.Second

	capturePrefix = "lightning-tripwire-"
	captureMode   = 0o700
	cgroupPrefix  = "0::/"
	slowPrefix    = "SLOW "
)

// sizeText is a size a team's key takes: a whole number of MiB or GiB.
var sizeText = regexp.MustCompile(`^([1-9][0-9]{0,6})([MG])$`)

// ParseSize is a size of a team's lightning_tripwire key in bytes: a whole number followed by M
// or G (binary, as systemd reads them), so every limit is a whole number of pages.
func ParseSize(s string) (int64, error) {
	m := sizeText.FindStringSubmatch(s)
	if m == nil {
		return 0, errors.New("must be a whole number of M or G, such as 3G")
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, err
	}
	shift := 20
	if m[2] == "G" {
		shift = 30
	}
	return n << shift, nil
}

// Tripwire is a team's trip line and hard limit, in bytes.
type Tripwire struct{ Trip, Max int64 }

// NewTripwire is the tripwire of a team's key: both sizes, the limit MinMargin or more above
// the line.
func NewTripwire(trip, maxSize string) (Tripwire, error) {
	t, err := ParseSize(trip)
	if err != nil {
		return Tripwire{}, fmt.Errorf("trip %w", err)
	}
	m, err := ParseSize(maxSize)
	if err != nil {
		return Tripwire{}, fmt.Errorf("max %w", err)
	}
	tw := Tripwire{Trip: t, Max: m}
	return tw, tw.check()
}

func (t Tripwire) check() error {
	if t.Trip <= 0 || t.Max-t.Trip < MinMargin {
		return errors.New("max must be at least 1G above trip, so the capture is done before the kill")
	}
	return nil
}

// High is the scope's MemoryHigh: halfway from the line to the limit, so a runaway trips the
// line before the kernel slows it, and is slowed while it is captured.
func (t Tripwire) High() int64 { return t.Trip + (t.Max-t.Trip)/2 }

// Text is the tripwire file's content.
func (t Tripwire) Text() string {
	return "trip=" + strconv.FormatInt(t.Trip, 10) + "\nmax=" + strconv.FormatInt(t.Max, 10) + "\n"
}

// ParseTripwire reads a tripwire file's content: exactly a trip= and a max= line, in bytes.
func ParseTripwire(text string) (Tripwire, error) {
	var tw Tripwire
	seen := map[string]bool{}
	for line := range strings.Lines(text) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		n, err := strconv.ParseInt(value, 10, 64)
		if !ok || err != nil || seen[key] {
			return Tripwire{}, fmt.Errorf("not a trip= and a max= line in bytes: %q", line)
		}
		seen[key] = true
		switch key {
		case "trip":
			tw.Trip = n
		case "max":
			tw.Max = n
		default:
			return Tripwire{}, fmt.Errorf("no key %q", key)
		}
	}
	if !seen["trip"] || !seen["max"] {
		return Tripwire{}, errors.New("a trip= and a max= line are required")
	}
	return tw, tw.check()
}

// ScopeMemory sets a user scope's MemoryHigh and MemoryMax (internal/systemd).
type ScopeMemory interface {
	SetUserScopeMemory(ctx context.Context, scope string, high, maxBytes int64) error
}

// Signaller sends a signal to one run of a program: its pid and start time (field 22 of its
// stat). A pid whose start time differs is another process, never signalled; one with no
// process is gone (fs.ErrNotExist).
type Signaller interface {
	Signal(pid, start string, sig syscall.Signal) error
}

// notEnded is an error that is never a process that ended: its cause is kept as text only, so
// gone cannot take a tripwire's unreadable file, or a failure after a trip, for an end.
type notEnded struct{ msg string }

func (e notEnded) Error() string { return e.msg }

func noEnd(what string, err error) error { return notEnded{what + ": " + err.Error()} }

// PauseWait is Watcher.Pause on the real clock. The bound is the constant PauseStep.
func PauseWait() <-chan time.Time { return time.After(PauseStep) }

// tripwireOf is the team's tripwire, beside the instance's cache folder; false without one.
func (w *Watcher) tripwireOf(logPath string) (Tripwire, bool, error) {
	file := filepath.Join(filepath.Dir(filepath.Dir(logPath)), TripwireName)
	// Opened without following a link and without waiting, then judged as opened: a file
	// swapped after a look could otherwise be a link followed or a pipe that blocks the watch.
	f, err := os.OpenFile(filepath.Clean(file), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Tripwire{}, false, nil
	case errors.Is(err, syscall.ELOOP):
		return Tripwire{}, false, fmt.Errorf("%s is not a regular file", file)
	case err != nil:
		return Tripwire{}, false, fmt.Errorf("reading %s: %w", file, err)
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file", file)
	}
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(f, 4096))
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return Tripwire{}, false, fmt.Errorf("reading %s: %w", file, err)
	}
	tw, err := ParseTripwire(string(data))
	if err != nil {
		return Tripwire{}, false, fmt.Errorf("%s: %w", file, err)
	}
	return tw, true, nil
}

// scopeOf is the process's own scope and its cgroup folder under Cgroup (W15).
func (w *Watcher) scopeOf(pid string) (string, string, error) {
	data, err := w.readProc(pid + "/cgroup")
	if err != nil {
		return "", "", err
	}
	for line := range strings.Lines(string(data)) {
		dir, ok := strings.CutPrefix(strings.TrimSpace(line), cgroupPrefix)
		if !ok {
			continue
		}
		unit := path.Base(dir)
		number, ok := strings.CutPrefix(unit, "app-flatpak-"+w.AppID+"-")
		number, isScope := strings.CutSuffix(number, ".scope")
		if _, err := strconv.Atoi(number); ok && isScope && err == nil {
			return unit, path.Clean(dir), nil
		}
		return "", "", fmt.Errorf("pid %s is in %s, not its own scope app-flatpak-%s-<n>.scope, so its tripwire cannot be set", pid, dir, w.AppID)
	}
	return "", "", fmt.Errorf("pid %s has no cgroup v2 line, so it has no own scope for its tripwire", pid)
}

// readCgroup is one of the scope's memory files.
// A cgroup file that cannot be read is an error of the tripwire, never a process that ended
// (gone), so it is never skipped.
func (w *Watcher) readCgroup(dir, name string) (string, error) {
	data, err := readRegular(w.Cgroup, path.Join(dir, name), "/sys/fs/cgroup/")
	if err != nil {
		return "", noEnd("reading /sys/fs/cgroup/"+dir+"/"+name, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// keepLimits sets the scope's MemoryHigh and MemoryMax to the tripwire when either differs, and
// checks systemd's answer in the cgroup (W15).
func (w *Watcher) keepLimits(ctx context.Context, unit, dir string, tw Tripwire) error {
	holds := func() (bool, error) {
		high, err := w.readCgroup(dir, "memory.high")
		if err != nil {
			return false, err
		}
		hard, err := w.readCgroup(dir, "memory.max")
		return high == strconv.FormatInt(tw.High(), 10) && hard == strconv.FormatInt(tw.Max, 10), err
	}
	ok, err := holds()
	if err != nil || ok {
		return err
	}
	if err := w.Units.SetUserScopeMemory(ctx, unit, tw.High(), tw.Max); err != nil {
		return fmt.Errorf("setting the tripwire on %s: %w", unit, err)
	}
	if ok, err = holds(); err != nil || !ok {
		return errors.Join(err, fmt.Errorf("the tripwire's limits do not hold on %s after systemd set them", unit))
	}
	_, err = fmt.Fprintf(w.Err, "agent-bus-lightning watch: tripwire on %s: trip line %d, MemoryHigh %d, MemoryMax %d\n", unit, tw.Trip, tw.High(), tw.Max)
	return err
}

// tripped reads the scope's memory: memory.current, its unreclaimable part (memory.stat's anon
// and shmem: there is no swap, so neither can be given back) and memory.events' high count. It
// trips when the unreclaimable part reaches the line; page cache, which the kernel frees at
// MemoryHigh, never trips it (W16).
func (w *Watcher) tripped(dir string, tw Tripwire) (reading, bool, error) {
	var r reading
	var err error
	if r.current, err = w.cgroupNumber(dir, "memory.current", ""); err != nil {
		return r, false, err
	}
	anon, err := w.cgroupNumber(dir, "memory.stat", "anon ")
	if err != nil {
		return r, false, err
	}
	shmem, err := w.cgroupNumber(dir, "memory.stat", "shmem ")
	if err != nil {
		return r, false, err
	}
	r.held = anon + shmem
	if r.high, err = w.cgroupNumber(dir, "memory.events", "high "); err != nil {
		return r, false, err
	}
	return r, r.held >= tw.Trip, nil
}

// reading is the scope's memory at a look.
type reading struct{ current, held, high int64 }

// cgroupNumber is a number of the scope's memory file: the whole file, or the line key starts.
func (w *Watcher) cgroupNumber(dir, name, key string) (int64, error) {
	text, err := w.readCgroup(dir, name)
	if err != nil {
		return 0, err
	}
	if key != "" {
		var found bool
		for line := range strings.Lines(text) {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), key); ok {
				text, found = v, true
				break
			}
		}
		if !found {
			return 0, fmt.Errorf("reading /sys/fs/cgroup/%s/%s: no %sline", dir, name, key)
		}
	}
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("reading /sys/fs/cgroup/%s/%s: %w", dir, name, err)
	}
	return n, nil
}

// tripwire is the instance's tripwire at one look: the limits kept, and on a trip the capture,
// the stop and the word to the desktop (W15-W20); in.tripped says whether it tripped.
func (w *Watcher) tripwire(ctx context.Context, p process, in *instance, logPath string, tw Tripwire, now time.Time) error {
	unit, dir, err := w.scopeOf(p.pid)
	if err != nil {
		return err
	}
	if err := w.keepLimits(ctx, unit, dir, tw); err != nil {
		return err
	}
	r, over, err := w.tripped(dir, tw)
	if err != nil || !over {
		return err
	}
	in.tripped = true
	folder := filepath.Join(filepath.Dir(logPath), capturePrefix+now.UTC().Format("20060102T150405Z")+"-"+p.pid)
	dirFile, err := makeFolder(folder)
	if err != nil {
		return err
	}
	tripErr := w.trip(ctx, p, dirFile, dir, logPath, now, fmt.Sprintf(
		"Lightning tripwire capture, %s\npid %s start %s, scope %s\nmemory.current %d, anon+shmem %d, memory.events high %d\n"+
			"trip line %d, MemoryHigh %d, MemoryMax %d\nThe parts were read before any signal; end.txt says how it ended, coredump.txt where its core is.\n",
		now.UTC().Format(time.RFC3339), p.pid, p.start, unit, r.current, r.held, r.high, tw.Trip, tw.High(), tw.Max))
	if err := errors.Join(tripErr, dirFile.Close()); err != nil {
		// After a trip every failure is reported, a part of a process that ended included.
		return noEnd("the tripwire of pid "+p.pid, err)
	}
	return nil
}

// makeFolder makes a capture folder, mode 0700, and holds it open: every part is created in the
// folder held, never through a path that could be swapped meanwhile.
func makeFolder(folder string) (*os.File, error) {
	if err := os.Mkdir(folder, captureMode); err != nil {
		return nil, fmt.Errorf("making the capture folder: %w", err)
	}
	f, err := os.OpenFile(folder, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("opening the capture folder: %w", err)
	}
	return f, nil
}

// trip is the capture, the stop and the word to the desktop, into the folder held.
func (w *Watcher) trip(ctx context.Context, p process, folder *os.File, dir, logPath string, now time.Time, summary string) error {
	captureErr := errors.Join(writePart(folder, "summary.txt", summary, nil), w.capture(folder, p.pid, dir, logPath))
	if _, err := fmt.Fprintf(w.Err, "agent-bus-lightning watch: pid %s tripped its memory line; captured in %s\n", p.pid, folder.Name()); err != nil {
		captureErr = errors.Join(captureErr, err)
	}
	how, aborted, stopErr := w.stop(p)
	endErr := writePart(folder, "end.txt", how+"\n", nil)
	var coreErr error
	if aborted {
		coreErr = w.coredump(ctx, folder, p.pid, now)
	}
	team := filepath.Base(filepath.Dir(filepath.Dir(logPath)))
	noteCtx, cancel := context.WithTimeout(ctx, toolBound)
	defer cancel()
	_, noteErr := w.Run.Run(noteCtx, execx.Cmd{Name: "notify-send", Args: []string{
		"--urgency=critical", "--app-name=Lightning", "Lightning (" + team + ") tripped its memory line",
		"Its instance was captured and stopped (" + how + "). Capture: " + folder.Name() + ". Reopen it from its team launcher.",
	}})
	return errors.Join(captureErr, stopErr, endErr, coreErr, noteErr)
}

// capture writes each part into the folder; a part that cannot be read says so in its file,
// and is part of the error (W17).
func (w *Watcher) capture(folder *os.File, pid, dir, logPath string) error {
	var errs []error
	copyProc := func(name string) func() (string, error) {
		return func() (string, error) {
			data, err := w.readProc(pid + "/" + name)
			return string(data), err
		}
	}
	parts := []struct {
		name string
		read func() (string, error)
	}{
		{"status", copyProc("status")},
		{"smaps_rollup", copyProc("smaps_rollup")},
		{"maps-counts.txt", func() (string, error) { return w.mapCounts(pid) }},
		{"fds.txt", func() (string, error) { return w.fds(pid) }},
		{"threads.txt", func() (string, error) {
			var b strings.Builder
			err := w.threads(&b, pid)
			return b.String(), err
		}},
		{"cgroup.txt", func() (string, error) {
			var b strings.Builder
			for _, name := range []string{"memory.current", "memory.high", "memory.max", "memory.events", "memory.stat"} {
				text, err := w.readCgroup(dir, name)
				if err != nil {
					return b.String(), err
				}
				fmt.Fprintf(&b, "%s\n%s\n\n", name, text)
			}
			return b.String(), nil
		}},
	}
	for _, part := range parts {
		text, err := part.read()
		if err != nil {
			errs = append(errs, fmt.Errorf("capturing %s: %w", part.name, err))
		}
		if err := writePart(folder, part.name, text, err); err != nil {
			errs = append(errs, err)
		}
	}
	tail, err := logTail(logPath)
	errs = append(errs, err, writePart(folder, "log-tail.txt", tail, err))
	var slow strings.Builder
	for line := range strings.Lines(tail) {
		if strings.HasPrefix(line, slowPrefix) {
			slow.WriteString(line)
		}
	}
	errs = append(errs, writePart(folder, "slow-lines.txt", slow.String(), err))
	return errors.Join(errs...)
}

// mapCounts counts the process's mappings: all, memfd ones, and QtQml's.
func (w *Watcher) mapCounts(pid string) (string, error) {
	data, err := w.readProc(pid + "/maps")
	if err != nil {
		return "", err
	}
	var all, memfd, qml int
	scan := bufio.NewScanner(bytes.NewReader(data))
	for scan.Scan() {
		all++
		if strings.Contains(scan.Text(), "/memfd:") {
			memfd++
		}
		if strings.Contains(scan.Text(), "QtQml") {
			qml++
		}
	}
	return fmt.Sprintf("mappings %d\nmemfd %d\nQtQml %d\n", all, memfd, qml), scan.Err()
}

// fds lists the process's open files: each descriptor and what it is.
func (w *Watcher) fds(pid string) (string, error) {
	entries, err := fs.ReadDir(w.Proc, pid+"/fd")
	if err != nil {
		return "", err
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int {
		x, errX := strconv.Atoi(a.Name())
		y, errY := strconv.Atoi(b.Name())
		if errX != nil || errY != nil {
			return strings.Compare(a.Name(), b.Name())
		}
		return x - y
	})
	var b strings.Builder
	for _, e := range entries {
		target, err := fs.ReadLink(w.Proc, pid+"/fd/"+e.Name())
		if gone(err) {
			continue
		}
		if err != nil {
			return b.String(), err
		}
		fmt.Fprintf(&b, "%s %s\n", e.Name(), target)
	}
	return b.String(), nil
}

// logTail is the log's last LogTail bytes, from the first line that starts in them.
func logTail(logPath string) (string, error) {
	f, err := os.OpenFile(filepath.Clean(logPath), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file", logPath)
	}
	if err != nil {
		return "", errors.Join(err, f.Close())
	}
	from := max(info.Size()-LogTail, 0)
	data, err := io.ReadAll(io.NewSectionReader(f, from, info.Size()-from))
	if err := errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	if from > 0 {
		if at := bytes.IndexByte(data, '\n'); at >= 0 {
			data = data[at+1:]
		}
	}
	return string(data), nil
}

// writePart creates one part of a capture in the folder held, mode 0600, never through a link
// and never over a file there; a part that could not be read says so first.
func writePart(folder *os.File, name, text string, readErr error) error {
	if readErr != nil {
		text = "not read: " + readErr.Error() + "\n" + text
	}
	rc, err := folder.SyscallConn()
	if err != nil {
		return err
	}
	fd, openErr := -1, error(nil)
	if err := rc.Control(func(dirFd uintptr) {
		fd, openErr = unix.Openat(int(dirFd), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, recordMode)
	}); err != nil {
		return err
	}
	if openErr != nil {
		return fmt.Errorf("creating %s in %s: %w", name, folder.Name(), openErr)
	}
	f := os.NewFile(uintptr(fd), filepath.Join(folder.Name(), name))
	_, writeErr := io.WriteString(f, text)
	return errors.Join(writeErr, f.Close())
}

// stop ends the one process (W18): SIGABRT, a wait while its core is dumped, SIGKILL when it
// neither ends nor dumps within the grace. It says how it ended, and whether SIGABRT ended it.
func (w *Watcher) stop(p process) (string, bool, error) {
	if err := w.Signal.Signal(p.pid, p.start, syscall.SIGABRT); gone(err) {
		return "ended before SIGABRT", false, nil
	} else if err != nil {
		return "SIGABRT failed: " + err.Error(), false, err
	}
	dumped := false
	for step := 0; step < graceSteps || (dumped && step < dumpSteps); step++ {
		<-w.Pause()
		ended, dumping, err := w.endState(p)
		switch {
		case err != nil:
			return "unknown after SIGABRT: " + err.Error(), false, err
		case ended && dumped:
			return "ended after SIGABRT, its core dumped", true, nil
		case ended:
			return "ended after SIGABRT", true, nil
		}
		dumped = dumped || dumping
	}
	if err := w.Signal.Signal(p.pid, p.start, syscall.SIGKILL); gone(err) {
		return "ended after SIGABRT", true, nil
	} else if err != nil {
		return "SIGKILL failed: " + err.Error(), false, err
	}
	for range killSteps {
		<-w.Pause()
		ended, _, err := w.endState(p)
		if err != nil {
			return "unknown after SIGKILL: " + err.Error(), false, err
		}
		if ended {
			return fmt.Sprintf("killed with SIGKILL, SIGABRT having left it running (core dumping seen: %t); no core", dumped), false, nil
		}
	}
	return "still running after SIGKILL", false, fmt.Errorf("pid %s still runs after SIGKILL", p.pid)
}

// endState is whether the process has ended (gone, its pid another's, or a zombie whose every
// thread is released: State Z or X with Threads 1, as internal/procend reads it), and whether
// the kernel is dumping its core.
func (w *Watcher) endState(p process) (bool, bool, error) {
	fields, err := w.stat(p.pid + "/stat")
	if gone(err) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if fields.start != p.start {
		return true, false, nil
	}
	data, err := w.readProc(p.pid + "/status")
	if gone(err) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	var state, threads, dumping string
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), ":")
		switch key {
		case "State":
			state = strings.TrimSpace(value)
		case "Threads":
			threads = strings.TrimSpace(value)
		case "CoreDumping":
			dumping = strings.TrimSpace(value)
		}
	}
	released := (strings.HasPrefix(state, "Z") || strings.HasPrefix(state, "X")) && threads == "1"
	return released, dumping == "1", nil
}

// coredump records systemd-coredump's entry for the pid, asked each pause until it lists it,
// and whether Lightning's debug extension is installed (W19).
func (w *Watcher) coredump(ctx context.Context, folder *os.File, pid string, since time.Time) error {
	// --since the trip, so an older core of a reused pid is never taken for this one.
	ask := execx.Cmd{Name: "coredumpctl", Args: []string{"--no-pager", "--since=@" + strconv.FormatInt(since.Unix(), 10), "info", pid}}
	run := func(c execx.Cmd) (execx.Result, error) {
		bounded, cancel := context.WithTimeout(ctx, toolBound)
		defer cancel()
		return w.Run.Run(bounded, c)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", ask.Line())
	var res execx.Result
	var err error
	for step := range coredumpSteps {
		if res, err = run(ask); err == nil {
			break
		}
		if execx.IsNotInstalled(err) || step == coredumpSteps-1 {
			fmt.Fprintf(&b, "no entry found (%v)\n", err)
			break
		}
		<-w.Pause()
	}
	b.Write(res.Stdout)
	b.Write(res.Stderr)
	debug := w.AppID + ".Debug"
	info, err := run(execx.Cmd{Name: "flatpak", Args: []string{"info", debug}})
	switch {
	case execx.IsNotInstalled(err):
		fmt.Fprintf(&b, "\ndebug extension %s: unknown, flatpak is not installed\n", debug)
	case err != nil:
		fmt.Fprintf(&b, "\ndebug extension %s: not installed, so the backtrace has no symbols (%s)\n", debug,
			strings.TrimSpace(string(info.Stderr)))
	default:
		fmt.Fprintf(&b, "\ndebug extension %s: installed\n", debug)
	}
	return writePart(folder, "coredump.txt", b.String(), nil)
}

// readRegular reads a file of fsys only when it is a regular file (W13); where names fsys in an
// error.
func readRegular(fsys fs.FS, name, where string) ([]byte, error) {
	if fsys == nil {
		return nil, errors.New("no " + where + " was given")
	}
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("reading %s%s: not a regular file", where, name)
	}
	return fs.ReadFile(fsys, name)
}
