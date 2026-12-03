package watch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

const (
	appID = "org.lightning_matrix.Lightning"
	// scope is the instance's own scope, where flatpak run puts it.
	scope     = "app-flatpak-" + appID + "-77.scope"
	scopePath = "user.slice/user-1000.slice/user@1000.service/app.slice/" + scope
	trip      = int64(3 << 30)
	hardMax   = int64(4 << 30)
)

// fakeUnits is systemd's set-property: it records each call and, like systemd, writes the
// scope's cgroup files, unless ignore is set.
type fakeUnits struct {
	cgroup fstest.MapFS
	calls  []string
	ignore bool
	err    error
}

func (u *fakeUnits) SetUserScopeMemory(_ context.Context, unit string, high, maxBytes int64) error {
	u.calls = append(u.calls, unit+" "+strconv.FormatInt(high, 10)+" "+strconv.FormatInt(maxBytes, 10))
	if u.err != nil {
		return u.err
	}
	if !u.ignore {
		u.cgroup[scopePath+"/memory.high"] = &fstest.MapFile{Data: []byte(strconv.FormatInt(high, 10) + "\n")}
		u.cgroup[scopePath+"/memory.max"] = &fstest.MapFile{Data: []byte(strconv.FormatInt(maxBytes, 10) + "\n")}
	}
	return nil
}

// fakeSignals records each signal and does what the scenario says the process does with it.
type fakeSignals struct {
	w    *world
	sent []syscall.Signal
	// on is what a signal does to the process; nil leaves it running.
	on map[syscall.Signal]func()
}

func (s *fakeSignals) Signal(p, startTime string, sig syscall.Signal) error {
	if p != strconv.Itoa(pid) || startTime != start {
		s.w.t.Fatalf("signalled pid %s start %s, not the instance", p, startTime)
	}
	s.sent = append(s.sent, sig)
	if do := s.on[sig]; do != nil {
		do()
	}
	return nil
}

// fakePauses counts the pauses and runs each one's step of the scenario.
type fakePauses struct {
	n      int
	onStep func(n int)
}

func (p *fakePauses) pause() <-chan time.Time {
	p.n++
	if p.onStep != nil {
		p.onStep(p.n)
	}
	ch := make(chan time.Time, 1)
	ch <- base
	return ch
}

// armed is the instance running in its own scope with a tripwire of 3G and 4G, its cgroup at
// 1 GiB with no high event, its log written at base and looked at once.
func (w *world) armed() {
	w.t.Helper()
	w.lightning(w.argv(), uid)
	w.armedFiles()
	w.writeLog(base)
	w.tick(base.Add(5 * time.Second))
}

// armedFiles is the tripwire file, the scope and the /proc files a capture reads.
func (w *world) armedFiles() {
	w.t.Helper()
	w.writeTripwire("trip=" + strconv.FormatInt(trip, 10) + "\nmax=" + strconv.FormatInt(hardMax, 10) + "\n")
	pidDir := strconv.Itoa(pid)
	w.proc[pidDir+"/cgroup"] = &fstest.MapFile{Data: []byte("0::/" + scopePath + "\n")}
	w.proc[pidDir+"/smaps_rollup"] = &fstest.MapFile{Data: []byte("Rss: 3145728 kB\nAnonymous: 3000000 kB\n")}
	w.proc[pidDir+"/maps"] = &fstest.MapFile{Data: []byte(
		"7f00-7f01 rw-s 00000000 00:01 1 /memfd:unknown-usage:QtQml (deleted)\n" +
			"7f01-7f02 rw-s 00000000 00:01 2 /memfd:unknown-usage:QtQml (deleted)\n" +
			"7f02-7f03 rw-s 00000000 00:01 3 /memfd:wayland-shm (deleted)\n" +
			"7f03-7f04 r-xp 00000000 00:01 4 /app/lib/libQt6Qml.so.6\n" +
			"7f04-7f05 rw-p 00000000 00:00 0 [heap]\n")}
	w.proc[pidDir+"/fd/0"] = &fstest.MapFile{Data: []byte("/dev/null"), Mode: fs.ModeSymlink}
	w.proc[pidDir+"/fd/7"] = &fstest.MapFile{Data: []byte("/memfd:unknown-usage:QtQml (deleted)"), Mode: fs.ModeSymlink}
	w.cgroup[scopePath+"/memory.current"] = &fstest.MapFile{Data: []byte(strconv.Itoa(1<<30) + "\n")}
	w.cgroup[scopePath+"/memory.high"] = &fstest.MapFile{Data: []byte("max\n")}
	w.cgroup[scopePath+"/memory.max"] = &fstest.MapFile{Data: []byte("5368709120\n")}
	w.cgroup[scopePath+"/memory.events"] = &fstest.MapFile{Data: []byte(
		"low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\noom_group_kill 0\n")}
	w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon 1073741824\nshmem 0\n")}
}

func (w *world) writeTripwire(text string) {
	w.t.Helper()
	if err := os.WriteFile(w.tripwireFile(), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) tripwireFile() string { return filepath.Join(w.instances, "team-a", TripwireName) }

// over puts the cgroup's memory at n bytes.
func (w *world) over(n int64) {
	w.cgroup[scopePath+"/memory.current"] = &fstest.MapFile{Data: []byte(strconv.FormatInt(n+1<<20, 10) + "\n")}
	w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon " + strconv.FormatInt(n-1<<20, 10) + "\nfile 1048576\nshmem 1048576\n")}
}

// ends is the process gone from /proc.
func (w *world) ends() {
	for name := range w.proc {
		if strings.HasPrefix(name, strconv.Itoa(pid)+"/") {
			delete(w.proc, name)
		}
	}
}

// dumping is the kernel writing the process's core.
func (w *world) dumping() {
	owner := strconv.Itoa(w.owner)
	w.proc[strconv.Itoa(pid)+"/status"] = &fstest.MapFile{Data: []byte(
		"Name:\tlightning-matri\nUid:\t" + owner + "\t" + owner + "\t" + owner + "\t" + owner +
			"\nVmRSS:\t 3145728 kB\nCoreDumping:\t1\n")}
}

// coredumps answers coredumpctl with no entry for the first misses asks, then the entry, and
// flatpak info with the debug extension absent.
func (w *world) coredumps(misses int) {
	asked := 0
	w.run.OnFunc([]string{"coredumpctl"}, func(execx.Cmd) (execx.Result, error) {
		asked++
		if asked <= misses {
			return execx.Result{ExitCode: 1, Stderr: []byte("No coredumps found.\n")}, nil
		}
		return execx.Result{Stdout: []byte("           PID: 4242\n        Signal: 6 (ABRT)\n  Stack trace of thread 4242:\n#0 0x1 n/a\n")}, nil
	})
	w.run.On([]string{"flatpak", "info", appID + ".Debug"}, execx.Result{ExitCode: 1, Stderr: []byte("error: " + appID + ".Debug not installed\n")})
	w.run.On([]string{"notify-send"}, execx.Result{})
}

// capture is the one capture folder beside the log.
func (w *world) capture() string {
	w.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(w.log()))
	if err != nil {
		w.t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "lightning-tripwire-") {
			found = append(found, filepath.Join(filepath.Dir(w.log()), e.Name()))
		}
	}
	if len(found) != 1 {
		w.t.Fatalf("capture folders %v", found)
	}
	return found[0]
}

func (w *world) captured(name string) string {
	w.t.Helper()
	file := filepath.Join(w.capture(), name)
	info, err := os.Lstat(file)
	if err != nil {
		w.t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		w.t.Fatalf("%s is not a regular file", file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

// TestW14WithoutATripwireNothingIsArmed holds that an instance with no tripwire file has no
// limit set, no cgroup read and no signal.
func TestW14WithoutATripwireNothingIsArmed(t *testing.T) {
	w := newWorld(t)
	w.w.Cgroup = nil // a read of it would panic
	w.lightning(w.argv(), uid)
	w.writeLog(base)
	w.tick(base.Add(5 * time.Second))
	w.grow(8 * gibInKiB)
	w.tick(base.Add(20 * time.Second))
	if len(w.units.calls) != 0 || len(w.signals.sent) != 0 || len(w.run.Calls()) != 0 {
		t.Fatalf("units %v signals %v ran %v", w.units.calls, w.signals.sent, w.run.Calls())
	}
}

// TestW14ABadTripwireIsAnError holds the file's grammar, its margin and that it is a regular file.
func TestW14ABadTripwireIsAnError(t *testing.T) {
	cases := map[string]string{
		"no max":         "trip=3221225472\n",
		"a word":         "trip=3G\nmax=4294967296\n",
		"another key":    "trip=3221225472\nmax=4294967296\nkill=1\n",
		"a key twice":    "trip=3221225472\ntrip=3221225472\nmax=4294967296\n",
		"a thin margin":  "trip=3221225472\nmax=3758096384\n",
		"max below trip": "trip=4294967296\nmax=3221225472\n",
		"zero":           "trip=0\nmax=4294967296\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.lightning(w.argv(), uid)
			w.writeTripwire(text)
			w.writeLog(base)
			err := w.w.Tick(context.Background(), base.Add(5*time.Second))
			if err == nil || !strings.Contains(err.Error(), w.tripwireFile()) {
				t.Fatalf("err %v", err)
			}
		})
	}
	t.Run("a link", func(t *testing.T) {
		w := newWorld(t)
		w.lightning(w.argv(), uid)
		target := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.WriteFile(target, []byte("trip=3221225472\nmax=4294967296\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, w.tripwireFile()); err != nil {
			t.Fatal(err)
		}
		w.writeLog(base)
		err := w.w.Tick(context.Background(), base.Add(5*time.Second))
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("err %v", err)
		}
	})
}

// TestW15TheScopesLimitsAreSetAndKept holds MemoryHigh and MemoryMax set on the instance's own
// scope once, set again when something put them back, and nothing set while they hold.
func TestW15TheScopesLimitsAreSetAndKept(t *testing.T) {
	w := newWorld(t)
	w.armed()
	want := scope + " 3758096384 4294967296"
	if !slices.Equal(w.units.calls, []string{want}) {
		t.Fatalf("set %v", w.units.calls)
	}
	if !strings.Contains(w.errOut.String(), scope) {
		t.Fatalf("no line names the scope: %q", w.errOut.String())
	}
	w.tick(base.Add(20 * time.Second))
	if len(w.units.calls) != 1 {
		t.Fatalf("set again while they held: %v", w.units.calls)
	}
	w.cgroup[scopePath+"/memory.max"] = &fstest.MapFile{Data: []byte("5368709120\n")}
	w.tick(base.Add(35 * time.Second))
	if !slices.Equal(w.units.calls, []string{want, want}) {
		t.Fatalf("not set again after a reload put the cap back: %v", w.units.calls)
	}
	if len(w.signals.sent) != 0 {
		t.Fatalf("signalled %v", w.signals.sent)
	}
}

// TestW15LimitsThatDoNotHoldAreAnError holds systemd's answer checked in the cgroup, and a
// failed set-property reported.
func TestW15LimitsThatDoNotHoldAreAnError(t *testing.T) {
	for name, set := range map[string]func(u *fakeUnits){
		"not applied": func(u *fakeUnits) { u.ignore = true },
		"refused":     func(u *fakeUnits) { u.err = errors.New("systemctl --user set-property: exit 1") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			set(w.units)
			w.lightning(w.argv(), uid)
			w.armedFiles()
			w.writeLog(base)
			err := w.w.Tick(context.Background(), base.Add(5*time.Second))
			if err == nil || !strings.Contains(err.Error(), scope) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// TestW15AnInstanceOutsideItsOwnScopeIsAnError holds that the limits are set only on the
// instance's own app-flatpak-<app id>-<n>.scope, never on a wrapping or another unit.
func TestW15AnInstanceOutsideItsOwnScopeIsAnError(t *testing.T) {
	for name, line := range map[string]string{
		"a wrapping unit": "0::/user.slice/user-1000.slice/user@1000.service/app.slice/app-gnome-x-1.scope\n",
		"another app":     "0::/user.slice/user-1000.slice/user@1000.service/app.slice/app-flatpak-org.other.App-3.scope\n",
		"cgroup v1 only":  "1:memory:/user.slice\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.lightning(w.argv(), uid)
			w.armedFiles()
			w.proc[strconv.Itoa(pid)+"/cgroup"] = &fstest.MapFile{Data: []byte(line)}
			w.writeLog(base)
			err := w.w.Tick(context.Background(), base.Add(5*time.Second))
			if err == nil || !strings.Contains(err.Error(), "own scope") {
				t.Fatalf("err %v", err)
			}
			if len(w.units.calls) != 0 {
				t.Fatalf("set %v", w.units.calls)
			}
		})
	}
}

// TestW16BelowTheLineNothingHappens holds that memory under the trip line with no high event
// captures and signals nothing, however silent the log.
func TestW16BelowTheLineNothingHappens(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.over(trip - 1)
	w.tick(base.Add(20 * time.Second))
	if len(w.signals.sent) != 0 || w.pauses.n != 0 {
		t.Fatalf("signals %v pauses %d", w.signals.sent, w.pauses.n)
	}
	if entries, err := os.ReadDir(filepath.Dir(w.log())); err != nil || len(entries) != 1 {
		t.Fatalf("the cache folder holds %v %v", entries, err)
	}
}

// TestW16PageCacheNeverTrips holds that only anon and shmem count: a scope full of page cache,
// with high events from the kernel freeing it, is not tripped.
func TestW16PageCacheNeverTrips(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.cgroup[scopePath+"/memory.current"] = &fstest.MapFile{Data: []byte(strconv.FormatInt(hardMax-1, 10) + "\n")}
	w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon 1073741824\nfile 3000000000\nshmem 0\n")}
	w.cgroup[scopePath+"/memory.events"] = &fstest.MapFile{Data: []byte("low 0\nhigh 12\nmax 0\noom 0\noom_kill 0\n")}
	w.tick(base.Add(20 * time.Second))
	if len(w.signals.sent) != 0 || w.pauses.n != 0 {
		t.Fatalf("signals %v pauses %d", w.signals.sent, w.pauses.n)
	}
}

// TestW16AMissingCgroupFileIsAnErrorNotAnEnd holds that an armed instance whose cgroup cannot
// be read is the look's error, never skipped as a process that ended.
func TestW16AMissingCgroupFileIsAnErrorNotAnEnd(t *testing.T) {
	w := newWorld(t)
	w.armed()
	delete(w.cgroup, scopePath+"/memory.stat")
	err := w.w.Tick(context.Background(), base.Add(20*time.Second))
	if err == nil || !strings.Contains(err.Error(), "memory.stat") || gone(err) {
		t.Fatalf("err %v", err)
	}
}

// TestW17TheCaptureHoldsEverythingBeforeAnySignal holds the folder: where, its mode, each part,
// and that every part was read before the first signal.
func TestW17TheCaptureHoldsEverythingBeforeAnySignal(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	var atSignal []string
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: func() {
		entries, err := os.ReadDir(w.capture())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			atSignal = append(atSignal, e.Name())
		}
		w.ends()
	}}
	w.tick(base.Add(20 * time.Second))
	folder := w.capture()
	if want := "lightning-tripwire-20261126T120020Z-4242"; filepath.Base(folder) != want {
		t.Fatalf("folder %s, want %s", filepath.Base(folder), want)
	}
	info, err := os.Lstat(folder)
	if err != nil || info.Mode().Perm() != 0o700 || !info.IsDir() {
		t.Fatalf("the folder: %v %v", info, err)
	}
	parts := []string{"cgroup.txt", "fds.txt", "log-tail.txt", "maps-counts.txt", "slow-lines.txt", "smaps_rollup", "status", "summary.txt", "threads.txt"}
	if !slices.Equal(atSignal, parts) {
		t.Fatalf("at the signal the folder held %v, want %v", atSignal, parts)
	}
	for name, wants := range map[string][]string{
		"summary.txt":     {"pid 4242 start 987654", scope, "anon+shmem 3221225472", "trip line 3221225472", "MemoryHigh 3758096384", "MemoryMax 4294967296"},
		"smaps_rollup":    {"Anonymous: 3000000 kB"},
		"status":          {"VmRSS:"},
		"maps-counts.txt": {"mappings 5\n", "memfd 3\n", "QtQml 2\n"},
		"fds.txt":         {"0 /dev/null\n", "7 /memfd:unknown-usage:QtQml (deleted)\n"},
		"threads.txt":     {"4242 lightning-matri R 90000 300 0", "4243 QSGRenderThread S 120 40 futex_wait_queue"},
		"cgroup.txt":      {"memory.current\n3222274048", "memory.events\nlow 0", "memory.stat\nanon", "memory.max\n4294967296", "memory.high\n3758096384"},
		"log-tail.txt":    {"scroll-memory rssKiB=1"},
	} {
		text := w.captured(name)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q:\n%s", name, want, text)
			}
		}
		info, err := os.Lstat(filepath.Join(folder, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}
	if !strings.Contains(w.errOut.String(), folder) {
		t.Fatalf("no line names the folder: %q", w.errOut.String())
	}
}

// TestW17TheLogTailStartsAtALineAndTheSlowLinesAreKept holds a long log cut to its last LogTail
// bytes from a line's start, and its SLOW lines kept apart.
func TestW17TheLogTailStartsAtALineAndTheSlowLinesAreKept(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	var b strings.Builder
	for b.Len() < 2*LogTail {
		b.WriteString("scroll-memory rssKiB=12345 bridgeBytes=0 rows=10\n")
	}
	b.WriteString("SLOW event $abc room=!r total=250ms\nSLOW sync gap=900ms\nscroll-memory rssKiB=99\n")
	if err := os.WriteFile(w.log(), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(w.log(), base, base); err != nil {
		t.Fatal(err)
	}
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	w.tick(base.Add(20 * time.Second))
	tail := w.captured("log-tail.txt")
	if len(tail) > LogTail || !strings.HasPrefix(tail, "scroll-memory rssKiB=12345") || !strings.HasSuffix(tail, "rssKiB=99\n") {
		t.Fatalf("the tail: %d bytes, starts %q", len(tail), tail[:min(len(tail), 40)])
	}
	if slow := w.captured("slow-lines.txt"); slow != "SLOW event $abc room=!r total=250ms\nSLOW sync gap=900ms\n" {
		t.Fatalf("slow lines %q", slow)
	}
}

// TestW17APartThatCannotBeReadIsRecordedAndTheStopStillHappens holds a failed part named in its
// file, the stop done anyway, and the failure reported after it.
func TestW17APartThatCannotBeReadIsRecordedAndTheStopStillHappens(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.proc[strconv.Itoa(pid)+"/smaps_rollup"].Mode = fs.ModeNamedPipe
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	err := w.w.Tick(context.Background(), base.Add(20*time.Second))
	if err == nil || !strings.Contains(err.Error(), "smaps_rollup") {
		t.Fatalf("err %v", err)
	}
	if !strings.Contains(w.captured("smaps_rollup"), "not read: ") {
		t.Fatalf("the part does not say it failed: %q", w.captured("smaps_rollup"))
	}
	if !slices.Equal(w.signals.sent, []syscall.Signal{syscall.SIGABRT}) {
		t.Fatalf("signals %v", w.signals.sent)
	}
}

// TestW18AnAbortThatEndsItIsTheWholeStop holds SIGABRT first and alone when the process ends.
func TestW18AnAbortThatEndsItIsTheWholeStop(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.pauses.onStep = func(n int) {
		if n == 3 {
			w.ends()
		}
	}
	w.tick(base.Add(20 * time.Second))
	if !slices.Equal(w.signals.sent, []syscall.Signal{syscall.SIGABRT}) {
		t.Fatalf("signals %v", w.signals.sent)
	}
	if end := w.captured("end.txt"); !strings.Contains(end, "ended after SIGABRT") {
		t.Fatalf("end.txt %q", end)
	}
}

// TestW18AnAbortIgnoredIsFollowedByAKill holds SIGKILL after graceSteps pauses when the process
// neither ends nor starts dumping, and never SIGTERM.
func TestW18AnAbortIgnoredIsFollowedByAKill(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGKILL: w.ends}
	w.tick(base.Add(20 * time.Second))
	if !slices.Equal(w.signals.sent, []syscall.Signal{syscall.SIGABRT, syscall.SIGKILL}) {
		t.Fatalf("signals %v", w.signals.sent)
	}
	if w.pauses.n != graceSteps+1 {
		t.Fatalf("paused %d times, want %d", w.pauses.n, graceSteps+1)
	}
	if end := w.captured("end.txt"); !strings.Contains(end, "SIGKILL") {
		t.Fatalf("end.txt %q", end)
	}
	if w.run.Called("coredumpctl") {
		t.Fatal("a core was looked for after a SIGKILL")
	}
}

// TestW18ACoreBeingDumpedIsWaitedFor holds no SIGKILL while the kernel writes the core, past the
// grace.
func TestW18ACoreBeingDumpedIsWaitedFor(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.dumping}
	w.pauses.onStep = func(n int) {
		if n == graceSteps*4 {
			w.ends()
		}
	}
	w.tick(base.Add(20 * time.Second))
	if !slices.Equal(w.signals.sent, []syscall.Signal{syscall.SIGABRT}) {
		t.Fatalf("signals %v", w.signals.sent)
	}
	if end := w.captured("end.txt"); !strings.Contains(end, "core dumped") {
		t.Fatalf("end.txt %q", end)
	}
}

// TestW18AProcessThatOutlivesTheKillIsAnError holds a process alive killSteps after SIGKILL as
// the watch's error.
func TestW18AProcessThatOutlivesTheKillIsAnError(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	err := w.w.Tick(context.Background(), base.Add(20*time.Second))
	if err == nil || !strings.Contains(err.Error(), "still runs after SIGKILL") {
		t.Fatalf("err %v", err)
	}
	if !slices.Equal(w.signals.sent, []syscall.Signal{syscall.SIGABRT, syscall.SIGKILL}) {
		t.Fatalf("signals %v", w.signals.sent)
	}
}

// TestW19TheCoredumpEntryAndTheDebugExtensionAreRecorded holds coredumpctl asked until it has
// the entry, and the debug extension's presence said.
func TestW19TheCoredumpEntryAndTheDebugExtensionAreRecorded(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(3)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	w.tick(base.Add(20 * time.Second))
	text := w.captured("coredump.txt")
	for _, want := range []string{"Signal: 6 (ABRT)", "debug extension " + appID + ".Debug: not installed", "coredumpctl --no-pager --since=@1795694420 info 4242"} {
		if !strings.Contains(text, want) {
			t.Errorf("coredump.txt lacks %q:\n%s", want, text)
		}
	}
	asks := 0
	for _, c := range w.run.Calls() {
		if c.Name == "coredumpctl" {
			asks++
			if !slices.Equal(c.Args, []string{"--no-pager", "--since=@1795694420", "info", "4242"}) {
				t.Errorf("coredumpctl %v", c.Args)
			}
		}
	}
	if asks != 4 {
		t.Fatalf("coredumpctl asked %d times", asks)
	}
}

// TestW19ACoreNeverFoundIsSaid holds coredumpctl's last answer kept when no entry comes.
func TestW19ACoreNeverFoundIsSaid(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(coredumpSteps + 10)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	w.tick(base.Add(20 * time.Second))
	if text := w.captured("coredump.txt"); !strings.Contains(text, "No coredumps found") || !strings.Contains(text, "no entry") {
		t.Fatalf("coredump.txt %q", text)
	}
}

// TestW20TheDesktopIsToldWhereTheCaptureIs holds one critical notification naming the team and
// the folder.
func TestW20TheDesktopIsToldWhereTheCaptureIs(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	w.tick(base.Add(20 * time.Second))
	var notes []execx.Cmd
	for _, c := range w.run.Calls() {
		if c.Name == "notify-send" {
			notes = append(notes, c)
		}
	}
	if len(notes) != 1 {
		t.Fatalf("notifications %v", notes)
	}
	line := strings.Join(notes[0].Args, " ")
	for _, want := range []string{"--urgency=critical", "team-a", w.capture()} {
		if !strings.Contains(line, want) {
			t.Errorf("notify-send %q lacks %q", line, want)
		}
	}
}

// TestW21AnInstanceIsTrippedOnce holds no second capture or signal for the same process.
func TestW21AnInstanceIsTrippedOnce(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGKILL: func() {}}
	if err := w.w.Tick(context.Background(), base.Add(20*time.Second)); err == nil {
		t.Fatal("a process that outlived its kill passed")
	}
	sent := len(w.signals.sent)
	w.tick(base.Add(35 * time.Second))
	if len(w.signals.sent) != sent {
		t.Fatalf("signalled again: %v", w.signals.sent)
	}
	w.capture()
}

// TestW14SizesAndTheFileText holds the sizes a team's key takes (a whole number of M or G) and
// the file apply writes from them, which the watch reads back.
func TestW14SizesAndTheFileText(t *testing.T) {
	for in, want := range map[string]int64{"3G": 3 << 30, "512M": 512 << 20, "10G": 10 << 30} {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "3", "G", "0G", "03G", "3g", "3K", "3T", "-3G", "3 G", "99999999999999G"} {
		if _, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) passed", in)
		}
	}
	tw, err := NewTripwire("3G", "4G")
	if err != nil || tw != (Tripwire{Trip: 3 << 30, Max: 4 << 30}) {
		t.Fatalf("%v %v", tw, err)
	}
	if tw.Text() != "trip=3221225472\nmax=4294967296\n" {
		t.Fatalf("%q", tw.Text())
	}
	back, err := ParseTripwire(tw.Text())
	if err != nil || back != tw {
		t.Fatalf("%v %v", back, err)
	}
	for _, pair := range [][2]string{{"3G", "3584M"}, {"4G", "3G"}, {"3G", "x"}, {"x", "4G"}} {
		if _, err := NewTripwire(pair[0], pair[1]); err == nil {
			t.Errorf("NewTripwire(%q, %q) passed", pair[0], pair[1])
		}
	}
}

// TestW18PauseWaitIsOnePauseStep holds the real pause, on synctest's clock.
func TestW18PauseWaitIsOnePauseStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		if got := <-PauseWait(); !got.Equal(start.Add(PauseStep)) {
			t.Fatalf("the pause ended at %v", got)
		}
	})
}

// errSignals is a signaller whose every signal fails as given.
type errSignals struct{ err error }

func (e errSignals) Signal(string, string, syscall.Signal) error { return e.err }

// TestW18TheStopsOtherEnds holds a process gone before SIGABRT, a released zombie, a process
// whose pid another took, and a signal that fails.
func TestW18TheStopsOtherEnds(t *testing.T) {
	gone := newWorld(t)
	gone.armed()
	gone.coredumps(0)
	gone.over(trip)
	gone.w.Signal = errSignals{fs.ErrNotExist}
	gone.tick(base.Add(20 * time.Second))
	if end := gone.captured("end.txt"); !strings.Contains(end, "ended before SIGABRT") {
		t.Fatalf("end.txt %q", end)
	}

	zombie := newWorld(t)
	zombie.armed()
	zombie.coredumps(0)
	zombie.over(trip)
	zombie.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: func() {
		zombie.proc[strconv.Itoa(pid)+"/status"] = &fstest.MapFile{Data: []byte("Name:\tx\nState:\tZ (zombie)\nThreads:\t1\n")}
	}}
	zombie.tick(base.Add(20 * time.Second))
	if end := zombie.captured("end.txt"); !strings.Contains(end, "ended after SIGABRT") {
		t.Fatalf("end.txt %q", end)
	}

	reused := newWorld(t)
	reused.armed()
	reused.coredumps(0)
	reused.over(trip)
	reused.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: func() {
		reused.proc[strconv.Itoa(pid)+"/stat"] = &fstest.MapFile{Data: []byte(strings.Replace(stat(pid, "x", "R", 1, 1), start, "1", 1))}
	}}
	reused.tick(base.Add(20 * time.Second))
	if len(reused.signals.sent) != 1 {
		t.Fatalf("signals %v", reused.signals.sent)
	}

	failing := newWorld(t)
	failing.armed()
	failing.coredumps(0)
	failing.over(trip)
	failing.w.Signal = errSignals{syscall.EPERM}
	if err := failing.w.Tick(context.Background(), base.Add(20*time.Second)); err == nil || !strings.Contains(err.Error(), "operation not permitted") {
		t.Fatalf("err %v", err)
	}
	if end := failing.captured("end.txt"); !strings.Contains(end, "SIGABRT failed") {
		t.Fatalf("end.txt %q", end)
	}
}

// TestW19NoCoredumpctlOrFlatpakIsSaid holds the core's record without either tool.
func TestW19NoCoredumpctlOrFlatpakIsSaid(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.run.OnError([]string{"coredumpctl"}, &execx.NotInstalledError{Name: "coredumpctl"})
	w.run.OnError([]string{"flatpak"}, &execx.NotInstalledError{Name: "flatpak"})
	w.run.On([]string{"notify-send"}, execx.Result{})
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	w.tick(base.Add(20 * time.Second))
	text := w.captured("coredump.txt")
	if !strings.Contains(text, "no entry found") || !strings.Contains(text, "unknown, flatpak is not installed") {
		t.Fatalf("coredump.txt %q", text)
	}
	installed := newWorld(t)
	installed.armed()
	installed.coredumps(0)
	installed.run.On([]string{"flatpak", "info", appID + ".Debug"}, execx.Result{})
	installed.over(trip)
	installed.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: installed.ends}
	installed.tick(base.Add(20 * time.Second))
	if text := installed.captured("coredump.txt"); !strings.Contains(text, ".Debug: installed") {
		t.Fatalf("coredump.txt %q", text)
	}
}

// TestW16AMalformedCgroupIsAnError holds each unreadable memory reading as the look's error.
func TestW16AMalformedCgroupIsAnError(t *testing.T) {
	for name, set := range map[string]func(w *world){
		"no anon line":   func(w *world) { w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte("shmem 0\n")} },
		"no shmem line":  func(w *world) { w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon 0\n")} },
		"a word":         func(w *world) { w.cgroup[scopePath+"/memory.current"] = &fstest.MapFile{Data: []byte("lots\n")} },
		"no high line":   func(w *world) { w.cgroup[scopePath+"/memory.events"] = &fstest.MapFile{Data: []byte("low 0\n")} },
		"a missing high": func(w *world) { delete(w.cgroup, scopePath+"/memory.high") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.armed()
			set(w)
			if err := w.w.Tick(context.Background(), base.Add(20*time.Second)); err == nil || gone(err) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// TestW14ATripwireThatIsAFolderIsAnError holds a directory at the tripwire file refused.
func TestW14ATripwireThatIsAFolderIsAnError(t *testing.T) {
	w := newWorld(t)
	w.lightning(w.argv(), uid)
	if err := os.Mkdir(w.tripwireFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	w.writeLog(base)
	if err := w.w.Tick(context.Background(), base.Add(5*time.Second)); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("err %v", err)
	}
}

// TestW17ACaptureFolderAlreadyThereIsAnError holds that a capture never writes into a folder it
// did not make.
func TestW17ACaptureFolderAlreadyThereIsAnError(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.over(trip)
	if err := os.Mkdir(filepath.Join(filepath.Dir(w.log()), "lightning-tripwire-20261126T120020Z-4242"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := w.w.Tick(context.Background(), base.Add(20*time.Second)); err == nil || !strings.Contains(err.Error(), "capture folder") {
		t.Fatalf("err %v", err)
	}
	if len(w.signals.sent) != 0 {
		t.Fatalf("signalled %v", w.signals.sent)
	}
}

// TestW17AnFdThatIsNoLinkIsRecorded holds an fd entry that cannot be read as a link named in
// fds.txt, and the stop still done.
func TestW17AnFdThatIsNoLinkIsRecorded(t *testing.T) {
	w := newWorld(t)
	w.armed()
	w.coredumps(0)
	w.over(trip)
	w.signals.on = map[syscall.Signal]func(){syscall.SIGABRT: w.ends}
	w.proc[strconv.Itoa(pid)+"/fd/9"] = &fstest.MapFile{Data: []byte("x")}
	err := w.w.Tick(context.Background(), base.Add(20*time.Second))
	if err == nil || !strings.Contains(err.Error(), "fds.txt") || len(w.signals.sent) != 1 {
		t.Fatalf("err %v signals %v", err, w.signals.sent)
	}
	if text := w.captured("fds.txt"); !strings.HasPrefix(text, "not read: ") || !strings.Contains(text, "0 /dev/null") {
		t.Fatalf("fds.txt %q", text)
	}
}
