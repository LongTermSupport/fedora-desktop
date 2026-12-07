package loadgen

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/duration"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The sampler's interval: SampleEvery by default, between MinSampleEvery and MaxSampleEvery.
const (
	SampleEvery    = 30 * time.Second
	MinSampleEvery = time.Second
	MaxSampleEvery = time.Hour
	// maxSampleFor is the longest --for, a run's own longest (LG5).
	maxSampleFor = 168 * time.Hour
	// lightningProgram is the program a Lightning process runs (argv[0]'s base name), and
	// lightningComm the kernel's 15-byte cut of it in /proc/<pid>/comm. internal/lightning/watch
	// holds the same two, but teamchat may not import it (project_repo_boundary).
	lightningProgram = "lightning-matrix"
	lightningComm    = "lightning-matri"
	tallyMode        = 0o600
	csvMode          = 0o600
)

// Kinds is every kind the generator makes, in the order the sampler's columns give them.
var Kinds = []string{
	KindPing, KindAnswer, KindText, KindReply, KindBig, KindNotice, KindReport, KindReceiptEvent,
	KindHumanMain, KindRead, KindQuestion, KindHumanThread, KindThread, KindClose, KindRetitle, KindPresence,
}

// CgroupStatKeys are the memory.stat keys of Lightning's cgroup a row holds, in bytes (pgfault
// and pgmajfault are counts): which kind of memory grows (RESEARCH.md 5.2, H7).
var CgroupStatKeys = []string{
	"anon", "file", "kernel", "kernel_stack", "pagetables", "sock", "shmem", "file_mapped",
	"slab", "anon_thp", "pgfault", "pgmajfault",
}

// The /proc/<pid>/status and smaps_rollup lines a row holds (KiB, Threads a count), and their
// columns.
var (
	statusKeys = []string{"VmRSS", "RssAnon", "RssFile", "RssShmem", "Threads"}
	statusCols = []string{"rss_kib", "rss_anon_kib", "rss_file_kib", "rss_shmem_kib", "threads"}
	rollupKeys = []string{"Pss", "Pss_Anon", "Pss_File", "Pss_Shmem"}
	rollupCols = []string{"pss_kib", "pss_anon_kib", "pss_file_kib", "pss_shmem_kib"}
)

// WriteTally replaces file with t as JSON, mode 0600, whole or not at all (LG9).
func WriteTally(file string, t Tally) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return fsx.WriteAtomic(file, "tally file", append(data, '\n'), tallyMode)
}

// ReadTally is file's tally; false when there is no file yet (LG12).
func ReadTally(file string) (Tally, bool, error) {
	data, err := os.ReadFile(filepath.Clean(file))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Tally{}, false, nil
	case err != nil:
		return Tally{}, false, fmt.Errorf("the tally file: %w", err)
	}
	var t Tally
	if err := json.Unmarshal(data, &t); err != nil {
		return Tally{}, false, fmt.Errorf("the tally file %s: %w", file, err)
	}
	return t, true, nil
}

// sampleFlags are sample's command line.
type sampleFlags struct {
	out, tally  string
	every, span time.Duration
}

func parseSample(args []string) (sampleFlags, error) {
	set := flag.NewFlagSet("sample", flag.ContinueOnError)
	var f sampleFlags
	set.StringVar(&f.out, "out", "", "")
	set.StringVar(&f.tally, "tally", "", "")
	set.DurationVar(&f.every, "every", SampleEvery, "")
	set.DurationVar(&f.span, "for", 0, "")
	if err := parse(set, args); err != nil {
		return sampleFlags{}, err
	}
	switch {
	case f.out == "":
		return sampleFlags{}, usagef("no --out")
	case f.every < MinSampleEvery || f.every > MaxSampleEvery:
		return sampleFlags{}, usagef("--every is %v, not %v to %v", f.every, MinSampleEvery, MaxSampleEvery)
	case f.span < 0 || f.span > maxSampleFor:
		return sampleFlags{}, usagef("--for is %v, not 0 (until stopped) to %v", f.span, maxSampleFor)
	}
	return f, nil
}

func sampleVerb(ctx context.Context, args []string, env Env) (term.ExitCode, error) {
	f, err := parseSample(args)
	if err != nil {
		return term.ExitUsage, err
	}
	s := &sampler{env: env, f: f}
	if err := s.run(ctx); err != nil {
		return term.ExitFailure, err
	}
	if _, err := fmt.Fprintln(env.Stdout, f.out); err != nil {
		return term.ExitFailure, err
	}
	return term.ExitOK, nil
}

// lightningProc is the one Lightning process sampled: a pid is reused, its start time with it is
// not. cgroup is its cgroup v2 path under /sys/fs/cgroup, without the leading "/".
type lightningProc struct{ pid, start, cgroup string }

// sampler is one sampling run.
type sampler struct {
	env  Env
	f    sampleFlags
	proc lightningProc
	out  *os.File
	rows int
}

// run finds Lightning, takes the first row before anything is written (so a refusal leaves no
// file), then a row every interval until ctx ends or --for has passed (LG10, LG13).
func (s *sampler) run(ctx context.Context) error {
	var err error
	if s.proc, err = s.find(); err != nil {
		return err
	}
	start := s.env.Clock.WallMS()
	row, err := s.row(start, start)
	if err != nil {
		return err
	}
	if err := s.create(); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.env.Stderr, "teamchat-loadgen: sampling Lightning pid %s (cgroup /%s) every %v into %s\n",
		s.proc.pid, s.proc.cgroup, s.f.every, s.f.out); err != nil {
		return errors.Join(err, s.out.Close())
	}
	return errors.Join(s.loop(ctx, start, row), s.out.Close())
}

// loop writes row, then takes and writes one at each interval from start.
func (s *sampler) loop(ctx context.Context, start int64, row []string) error {
	every := s.f.every.Milliseconds()
	for k := int64(1); ; k++ {
		if err := s.write(row); err != nil {
			return err
		}
		at := start + k*every
		if s.f.span > 0 && at-start > s.f.span.Milliseconds() {
			return nil
		}
		stopped, err := s.waitUntil(ctx, at)
		if err != nil || stopped {
			return err
		}
		if row, err = s.row(start, s.env.Clock.WallMS()); err != nil {
			return err
		}
	}
}

// waitUntil sleeps until at on the clock; true when ctx ended first (a stop, LG13).
func (s *sampler) waitUntil(ctx context.Context, at int64) (bool, error) {
	if wait := at - s.env.Clock.WallMS(); wait > 0 {
		d, err := duration.Times(int(wait), time.Millisecond)
		if err != nil {
			return false, err
		}
		err = s.env.Clock.Sleep(ctx, d)
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
	return ctx.Err() != nil, nil
}

// create makes --out, which must not exist, mode 0600, and writes the header (LG15).
func (s *sampler) create() error {
	f, err := os.OpenFile(filepath.Clean(s.f.out), os.O_WRONLY|os.O_CREATE|os.O_EXCL, csvMode)
	if err != nil {
		return fmt.Errorf("the samples file (a new file each run): %w", err)
	}
	s.out = f
	if err := s.writeLine(header()); err != nil {
		return errors.Join(err, f.Close())
	}
	return nil
}

func (s *sampler) write(row []string) error {
	if err := s.writeLine(row); err != nil {
		return err
	}
	s.rows++
	return nil
}

// writeLine appends one CSV line and syncs it, so a run cut short keeps every row written.
func (s *sampler) writeLine(fields []string) error {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write(fields); err != nil {
		return err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	if _, err := s.out.Write(b.Bytes()); err != nil {
		return fmt.Errorf("writing %s: %w", s.f.out, err)
	}
	return s.out.Sync()
}

// header is the CSV's columns (LG11, LG12).
func header() []string {
	cols := []string{"time_utc", "elapsed_s", "pid"}
	cols = append(cols, statusCols...)
	cols = append(cols, rollupCols...)
	cols = append(cols, "utime_ticks", "stime_ticks", "cg_memory_current", "cg_cpu_usage_usec")
	for _, k := range CgroupStatKeys {
		cols = append(cols, "cg_"+k)
	}
	cols = append(cols, "tally", "events_total")
	for _, k := range Kinds {
		cols = append(cols, "ev_"+k)
	}
	return cols
}

// find is this user's one running Lightning (LG15): comm Lightning's, argv[0] lightning-matrix,
// real uid env.UID.
func (s *sampler) find() (lightningProc, error) {
	entries, err := fs.ReadDir(s.env.Proc, ".")
	if err != nil {
		return lightningProc{}, fmt.Errorf("listing /proc: %w", err)
	}
	var found []lightningProc
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil || !e.IsDir() {
			continue
		}
		p, ok, err := s.lightning(e.Name())
		switch {
		case ended(err):
			continue
		case err != nil:
			return lightningProc{}, err
		case ok:
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		return lightningProc{}, fmt.Errorf("no Lightning process of uid %d is running: start it, signed in, first", s.env.UID)
	case 1:
		return found[0], nil
	}
	pids := make([]string, len(found))
	for i, p := range found {
		pids[i] = p.pid
	}
	return lightningProc{}, fmt.Errorf("%d Lightning processes of uid %d run (pids %s): the sampler reads one instance", len(found), s.env.UID, strings.Join(pids, ", "))
}

// lightning is pid when it is a Lightning process of env.UID.
func (s *sampler) lightning(pid string) (lightningProc, bool, error) {
	comm, err := s.readProc(pid, "comm")
	if err != nil || strings.TrimSpace(string(comm)) != lightningComm {
		return lightningProc{}, false, err
	}
	argv, err := s.readProc(pid, "cmdline")
	if err != nil {
		return lightningProc{}, false, err
	}
	arg0 := strings.SplitN(string(argv), "\x00", 2)[0]
	if filepath.Base(arg0) != lightningProgram {
		return lightningProc{}, false, nil
	}
	status, err := s.readProc(pid, "status")
	if err != nil {
		return lightningProc{}, false, err
	}
	if uid := fields(status)["Uid"]; uid != strconv.Itoa(s.env.UID) {
		return lightningProc{}, false, nil
	}
	return s.identity(pid)
}

// identity is pid's start time and cgroup now.
func (s *sampler) identity(pid string) (lightningProc, bool, error) {
	stat, err := s.stat(pid)
	if err != nil {
		return lightningProc{}, false, err
	}
	cg, err := s.readProc(pid, "cgroup")
	if err != nil {
		return lightningProc{}, false, err
	}
	for line := range strings.Lines(string(cg)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "0::/"); ok {
			return lightningProc{pid: pid, start: stat.start, cgroup: rest}, true, nil
		}
	}
	return lightningProc{}, false, fmt.Errorf("/proc/%s/cgroup has no cgroup v2 line", pid)
}

// row is one sample of the process, its cgroup and the tally, at now (LG11, LG12, LG14).
func (s *sampler) row(start, now int64) ([]string, error) {
	p := s.proc
	again, _, err := s.identity(p.pid)
	if ended(err) || (err == nil && again.start != p.start) {
		return nil, fmt.Errorf("the Lightning of pid %s ended after %s", p.pid, s.rowCount())
	}
	if err != nil {
		return nil, err
	}
	if again.cgroup != p.cgroup {
		return nil, fmt.Errorf("the Lightning of pid %s moved from cgroup /%s to /%s after %s", p.pid, p.cgroup, again.cgroup, s.rowCount())
	}
	row := []string{time.UnixMilli(now).UTC().Format(time.RFC3339), strconv.FormatInt((now-start)/1000, 10), p.pid}
	for _, part := range []struct {
		file string
		keys []string
	}{{"status", statusKeys}, {"smaps_rollup", rollupKeys}} {
		values, err := s.procValues(p.pid, part.file, part.keys)
		if err != nil {
			return nil, err
		}
		row = append(row, values...)
	}
	stat, err := s.stat(p.pid)
	if err != nil {
		return nil, err
	}
	row = append(row, stat.utime, stat.stime)
	cg, err := s.cgroupValues()
	if err != nil {
		return nil, err
	}
	row = append(row, cg...)
	events, err := s.events()
	if err != nil {
		return nil, err
	}
	return append(row, events...), nil
}

func (s *sampler) rowCount() string {
	if s.rows == 1 {
		return "1 row"
	}
	return fmt.Sprintf("%d rows", s.rows)
}

// procValues are keys' first numbers in /proc/<pid>/<file>; a missing one is an error.
func (s *sampler) procValues(pid, file string, keys []string) ([]string, error) {
	data, err := s.readProc(pid, file)
	if ended(err) {
		return nil, fmt.Errorf("the Lightning of pid %s ended after %s", pid, s.rowCount())
	}
	if err != nil {
		return nil, err
	}
	return pick(fields(data), keys, "/proc/"+pid+"/"+file)
}

// cgroupValues are memory.current, cpu.stat's usage_usec and the memory.stat keys.
func (s *sampler) cgroupValues() ([]string, error) {
	dir := s.proc.cgroup
	current, err := s.readCgroup(dir + "/memory.current")
	if err != nil {
		return nil, err
	}
	cpu, err := s.readCgroup(dir + "/cpu.stat")
	if err != nil {
		return nil, err
	}
	usage, err := pick(spaced(cpu), []string{"usage_usec"}, "/sys/fs/cgroup/"+dir+"/cpu.stat")
	if err != nil {
		return nil, err
	}
	mem, err := s.readCgroup(dir + "/memory.stat")
	if err != nil {
		return nil, err
	}
	stat, err := pick(spaced(mem), CgroupStatKeys, "/sys/fs/cgroup/"+dir+"/memory.stat")
	if err != nil {
		return nil, err
	}
	return append(append([]string{strings.TrimSpace(string(current))}, usage...), stat...), nil
}

// events is the tally column and the run's events so far by kind, made and extra (LG12).
func (s *sampler) events() ([]string, error) {
	var t Tally
	state := "absent"
	if s.f.tally != "" {
		var ok bool
		var err error
		if t, ok, err = ReadTally(s.f.tally); err != nil {
			return nil, err
		}
		if ok {
			state = "read"
		}
	}
	total := int64(0)
	counts := make([]string, len(Kinds))
	for i, k := range Kinds {
		n := t.Made[k] + t.Extra[k]
		total += n
		counts[i] = strconv.FormatInt(n, 10)
	}
	return append([]string{state, strconv.FormatInt(total, 10)}, counts...), nil
}

// procStat is the fields of a /proc stat line a row uses.
type procStat struct{ utime, stime, start string }

// stat reads /proc/<pid>/stat; the name is in parentheses and may hold anything, so the fields
// are counted from the last ")".
func (s *sampler) stat(pid string) (procStat, error) {
	data, err := s.readProc(pid, "stat")
	if err != nil {
		return procStat{}, err
	}
	line := strings.TrimSpace(string(data))
	closing := strings.LastIndex(line, ")")
	if closing < 0 {
		return procStat{}, fmt.Errorf("/proc/%s/stat is not a stat line", pid)
	}
	rest := strings.Fields(line[closing+1:])
	// rest[0] is field 3 (state); utime, stime and starttime are fields 14, 15 and 22.
	const utime, stime, start = 11, 12, 19
	if len(rest) <= start {
		return procStat{}, fmt.Errorf("/proc/%s/stat has too few fields", pid)
	}
	return procStat{utime: rest[utime], stime: rest[stime], start: rest[start]}, nil
}

func (s *sampler) readProc(pid, name string) ([]byte, error) {
	return readRegular(s.env.Proc, pid+"/"+name, "/proc/")
}

func (s *sampler) readCgroup(name string) ([]byte, error) {
	return readRegular(s.env.Cgroup, name, "/sys/fs/cgroup/")
}

// readRegular reads name only when it is a regular file: a named pipe would block the read for
// ever (as watch W13).
func readRegular(fsys fs.FS, name, where string) ([]byte, error) {
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s%s is not a regular file", where, name)
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("reading %s%s: %w", where, name, err)
	}
	return data, nil
}

// ended is whether err is a process that ended between two reads.
func ended(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

// fields are a "Key: value unit" file's first words by key (/proc status, smaps_rollup).
func fields(data []byte) map[string]string {
	out := map[string]string{}
	scan := bufio.NewScanner(bytes.NewReader(data))
	for scan.Scan() {
		key, value, ok := strings.Cut(scan.Text(), ":")
		if words := strings.Fields(value); ok && len(words) > 0 {
			out[key] = words[0]
		}
	}
	return out
}

// spaced are a "key value" file's values by key (memory.stat, cpu.stat).
func spaced(data []byte) map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(string(data)) {
		if words := strings.Fields(line); len(words) == 2 {
			out[words[0]] = words[1]
		}
	}
	return out
}

// pick is keys' values, each a whole number; a missing or other one is an error naming file.
func pick(values map[string]string, keys []string, file string) ([]string, error) {
	out := make([]string, len(keys))
	for i, k := range keys {
		v, ok := values[k]
		if !ok {
			return nil, fmt.Errorf("%s has no %s", file, k)
		}
		if _, err := strconv.ParseInt(v, 10, 64); err != nil {
			return nil, fmt.Errorf("%s's %s is %q, not a number", file, k, v)
		}
		out[i] = v
	}
	return out, nil
}
