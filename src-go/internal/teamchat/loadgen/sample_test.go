package loadgen

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const (
	sampleUID = 1000
	lightPID  = "4242"
	scopePath = "user.slice/user-1000.slice/user@1000.service/app.slice/app-flatpak-org.lightning_matrix.Lightning-7.scope"
)

// world is a fake /proc and /sys/fs/cgroup with one Lightning in it, at rss KiB.
type world struct {
	proc, cgroup fstest.MapFS
}

func newWorld() *world {
	w := &world{proc: fstest.MapFS{}, cgroup: fstest.MapFS{}}
	w.process(lightPID, "lightning-matri", "/app/bin/lightning-matrix\x00--log-file\x00/x.log\x00", sampleUID, "77")
	// Another user's Lightning and an unrelated process are not this sampler's.
	w.process("17", "lightning-matri", "/app/bin/lightning-matrix\x00", 0, "5")
	w.process("18", "bash", "bash\x00", sampleUID, "6")
	w.proc["self"] = &fstest.MapFile{Data: []byte("not a process")}
	w.set(lightPID, 100000)
	return w
}

func (w *world) process(pid, comm, cmdline string, uid int, start string) {
	w.proc[pid+"/comm"] = &fstest.MapFile{Data: []byte(comm + "\n")}
	w.proc[pid+"/cmdline"] = &fstest.MapFile{Data: []byte(cmdline)}
	w.proc[pid+"/status"] = &fstest.MapFile{Data: fmt.Appendf(nil, "Name:\t%s\nUid:\t%d\t%d\t%d\t%d\nVmRSS:\t1 kB\n", comm, uid, uid, uid, uid)}
	w.proc[pid+"/stat"] = &fstest.MapFile{Data: fmt.Appendf(nil, "%s (%s) S 1 1 1 0 -1 0 0 0 0 0 10 20 0 0 20 0 9 0 %s 0 0\n", pid, comm, start)}
	w.proc[pid+"/cgroup"] = &fstest.MapFile{Data: []byte("0::/" + scopePath + "\n")}
}

// set gives the Lightning process rss KiB, and everything else in proportion.
func (w *world) set(pid string, rss int) {
	w.proc[pid+"/status"] = &fstest.MapFile{Data: fmt.Appendf(nil,
		"Name:\tlightning-matri\nUid:\t%d\t%d\t%d\t%d\nThreads:\t31\nVmRSS:\t%d kB\nRssAnon:\t%d kB\nRssFile:\t%d kB\nRssShmem:\t%d kB\n",
		sampleUID, sampleUID, sampleUID, sampleUID, rss, rss/2, rss/4, rss/8)}
	w.proc[pid+"/smaps_rollup"] = &fstest.MapFile{Data: fmt.Appendf(nil,
		"00400000-ffffffff ---p 00000000 00:00 0 [rollup]\nRss: %d kB\nPss: %d kB\nPss_Dirty: 1 kB\nPss_Anon: %d kB\nPss_File: %d kB\nPss_Shmem: %d kB\n",
		rss, rss-10, rss/2, rss/4-10, rss/8)}
	w.proc[pid+"/stat"] = &fstest.MapFile{Data: fmt.Appendf(nil,
		"%s (lightning-matri) S 1 1 1 0 -1 0 0 0 0 0 %d %d 0 0 20 0 31 0 77 0 0\n", pid, rss/1000, rss/2000)}
	var stat strings.Builder
	for i, k := range CgroupStatKeys {
		fmt.Fprintf(&stat, "%s %d\n", k, rss*1024+i)
	}
	stat.WriteString("unevictable 0\n")
	w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte(stat.String())}
	w.cgroup[scopePath+"/memory.current"] = &fstest.MapFile{Data: fmt.Appendf(nil, "%d\n", rss*1024)}
	w.cgroup[scopePath+"/cpu.stat"] = &fstest.MapFile{Data: fmt.Appendf(nil, "usage_usec %d\nuser_usec 1\nsystem_usec 1\n", rss*3)}
}

func (w *world) env(c *stepClock, out, errOut *bytes.Buffer) Env {
	return Env{Stdout: out, Stderr: errOut, Clock: c, Proc: w.proc, Cgroup: w.cgroup, UID: sampleUID}
}

func sampleCLI(ctx context.Context, w *world, c *stepClock, args ...string) ran {
	var out, errOut bytes.Buffer
	code := Main(ctx, append([]string{"sample"}, args...), w.env(c, &out, &errOut))
	return ran{code, out.String(), errOut.String()}
}

func readCSV(t *testing.T, file string) (map[string]int, [][]string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(rows) == 0 {
		t.Fatalf("%s is not a CSV with a header: %v", file, err)
	}
	col := map[string]int{}
	for i, name := range rows[0] {
		col[name] = i
	}
	return col, rows[1:]
}

// LG10, LG11: a row at once and then every --every, each the process's and its cgroup's numbers.
func TestLG10SamplesEveryIntervalUntilFor(t *testing.T) {
	w := newWorld()
	c := newStepClock()
	rss := 100000
	c.onSleep = func() {
		rss += 50000
		w.set(lightPID, rss)
	}
	out := filepath.Join(t.TempDir(), "samples.csv")
	r := sampleCLI(t.Context(), w, c, "--out", out, "--for", "90s")
	if r.code != term.ExitOK || r.stdout != out+"\n" || !strings.Contains(r.stderr, "pid "+lightPID) {
		t.Fatalf("sample: %+v", r)
	}
	col, rows := readCSV(t, out)
	if len(rows) != 4 {
		t.Fatalf("%d rows for 90s at 30s, want 4 (0, 30, 60, 90 s): %v", len(rows), rows)
	}
	for i, row := range rows {
		want := map[string]string{
			"elapsed_s":         fmt.Sprint(30 * i),
			"pid":               lightPID,
			"rss_kib":           fmt.Sprint(100000 + 50000*i),
			"rss_anon_kib":      fmt.Sprint((100000 + 50000*i) / 2),
			"pss_kib":           fmt.Sprint(100000 + 50000*i - 10),
			"pss_anon_kib":      fmt.Sprint((100000 + 50000*i) / 2),
			"threads":           "31",
			"utime_ticks":       fmt.Sprint((100000 + 50000*i) / 1000),
			"cg_memory_current": fmt.Sprint((100000 + 50000*i) * 1024),
			"cg_cpu_usage_usec": fmt.Sprint((100000 + 50000*i) * 3),
			"cg_anon":           fmt.Sprint((100000 + 50000*i) * 1024),
			"tally":             "absent",
			"events_total":      "0",
		}
		for name, v := range want {
			j, ok := col[name]
			if !ok {
				t.Fatalf("no column %s in %v", name, col)
			}
			if row[j] != v {
				t.Errorf("row %d %s = %s, want %s", i, name, row[j], v)
			}
		}
		if !strings.HasPrefix(row[col["time_utc"]], "20") || !strings.HasSuffix(row[col["time_utc"]], "Z") {
			t.Errorf("row %d time %q", i, row[col["time_utc"]])
		}
	}
	info, err := os.Stat(out)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the CSV's mode: %v %v", info, err)
	}
}

// LG11: every row has the header's columns: the process's, its cgroup's (each memory.stat key),
// the tally's state and total, and one per kind.
func TestLG11EveryRowHasTheHeadersColumns(t *testing.T) {
	w := newWorld()
	out := filepath.Join(t.TempDir(), "samples.csv")
	if r := sampleCLI(t.Context(), w, newStepClock(), "--out", out, "--every", "1s", "--for", "1s"); r.code != term.ExitOK {
		t.Fatalf("sample: %+v", r)
	}
	col, rows := readCSV(t, out)
	if want := 3 + len(statusCols) + len(rollupCols) + 4 + len(CgroupStatKeys) + 2 + len(Kinds); len(col) != want {
		t.Fatalf("%d columns, want %d", len(col), want)
	}
	for _, k := range CgroupStatKeys {
		if _, ok := col["cg_"+k]; !ok {
			t.Errorf("no column cg_%s", k)
		}
	}
	for _, row := range rows {
		if len(row) != len(col) {
			t.Errorf("a row of %d fields under %d columns", len(row), len(col))
		}
	}
}

// LG12: the run's cumulative events, by kind, from the tally file as it is at each row.
func TestLG12EventCountsFromTheTallyFile(t *testing.T) {
	w := newWorld()
	c := newStepClock()
	tally := filepath.Join(t.TempDir(), "tally.json")
	n := int64(0)
	c.onSleep = func() {
		n += 5
		if err := WriteTally(tally, Tally{Made: map[string]int64{KindPing: n, KindAnswer: n}, Extra: map[string]int64{KindQuestion: 1}, Units: map[string]int64{}}); err != nil {
			t.Error(err)
		}
	}
	out := filepath.Join(t.TempDir(), "samples.csv")
	if r := sampleCLI(t.Context(), w, c, "--out", out, "--tally", tally, "--every", "10s", "--for", "20s"); r.code != term.ExitOK {
		t.Fatalf("sample: %+v", r)
	}
	col, rows := readCSV(t, out)
	if len(rows) != 3 {
		t.Fatalf("rows %v", rows)
	}
	wants := []struct{ tally, total, ping, question string }{{"absent", "0", "0", "0"}, {"read", "11", "5", "1"}, {"read", "21", "10", "1"}}
	for i, want := range wants {
		row := rows[i]
		got := []string{row[col["tally"]], row[col["events_total"]], row[col["ev_ping"]], row[col["ev_question"]]}
		if got[0] != want.tally || got[1] != want.total || got[2] != want.ping || got[3] != want.question {
			t.Errorf("row %d: tally, total, ping, question = %v, want %+v", i, got, want)
		}
	}
	for _, k := range Kinds {
		if _, ok := col["ev_"+k]; !ok {
			t.Errorf("no column for kind %s", k)
		}
	}
}

// LG13: an interrupt ends the sampling as a pass, the rows so far kept.
func TestLG13InterruptEndsTheSampling(t *testing.T) {
	w := newWorld()
	c := newStepClock()
	ctx, cancel := context.WithCancel(t.Context())
	sleeps := 0
	c.onSleep = func() {
		sleeps++
		if sleeps == 2 {
			cancel()
		}
	}
	out := filepath.Join(t.TempDir(), "samples.csv")
	r := sampleCLI(ctx, w, c, "--out", out)
	if r.code != term.ExitOK || r.stdout != out+"\n" {
		t.Fatalf("interrupted sample: %+v", r)
	}
	if _, rows := readCSV(t, out); len(rows) != 2 {
		t.Fatalf("rows %v", rows)
	}
}

// LG14: Lightning ending, or another process taking its pid, fails the sampling, the rows kept.
func TestLG14LightningEndingFailsTheSampling(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(w *world)
	}{
		{"ended", func(w *world) {
			for _, f := range []string{"comm", "cmdline", "status", "stat", "cgroup", "smaps_rollup"} {
				delete(w.proc, lightPID+"/"+f)
			}
		}},
		{"pid reused", func(w *world) {
			w.process(lightPID, "lightning-matri", "/app/bin/lightning-matrix\x00", sampleUID, "99")
		}},
		{"moved cgroup", func(w *world) {
			w.proc[lightPID+"/cgroup"] = &fstest.MapFile{Data: []byte("0::/elsewhere.scope\n")}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			c := newStepClock()
			c.onSleep = func() { tc.change(w) }
			out := filepath.Join(t.TempDir(), "samples.csv")
			r := sampleCLI(t.Context(), w, c, "--out", out)
			if r.code != term.ExitFailure || !strings.Contains(r.stderr, lightPID) || !strings.Contains(r.stderr, "1 row") {
				t.Fatalf("sample: %+v", r)
			}
			if _, rows := readCSV(t, out); len(rows) != 1 {
				t.Fatalf("rows %v", rows)
			}
		})
	}
}

// LG15: the refusals, before any row is written.
func TestLG15Refusals(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing.csv")
	if err := os.WriteFile(existing, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	badTally := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badTally, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := func() string { return filepath.Join(t.TempDir(), "s.csv") }
	cases := []struct {
		name  string
		world func(w *world)
		args  []string
		code  term.ExitCode
		says  string
	}{
		{"no --out", nil, nil, term.ExitUsage, "--out"},
		{"every too short", nil, []string{"--out", fresh(), "--every", "500ms"}, term.ExitUsage, "--every"},
		{"every too long", nil, []string{"--out", fresh(), "--every", "2h"}, term.ExitUsage, "--every"},
		{"for negative", nil, []string{"--out", fresh(), "--for", "-1s"}, term.ExitUsage, "--for"},
		{"argument", nil, []string{"--out", fresh(), "extra"}, term.ExitUsage, "extra"},
		{"existing out", nil, []string{"--out", existing}, term.ExitFailure, "exists"},
		{"bad tally", nil, []string{"--out", fresh(), "--tally", badTally}, term.ExitFailure, "tally"},
		{"tally a folder", nil, []string{"--out", fresh(), "--tally", dir}, term.ExitFailure, "tally"},
		{"out in no folder", nil, []string{"--out", filepath.Join(dir, "gone", "s.csv")}, term.ExitFailure, "samples file"},
		{"no lightning", func(w *world) { delete(w.proc, lightPID+"/comm") }, []string{"--out", fresh()}, term.ExitFailure, "no Lightning"},
		{"two lightnings", func(w *world) {
			w.process("5000", "lightning-matri", "/app/bin/lightning-matrix\x00", sampleUID, "8")
		}, []string{"--out", fresh()}, term.ExitFailure, "2 Lightning"},
		{"comm but another program", func(w *world) {
			w.proc[lightPID+"/cmdline"] = &fstest.MapFile{Data: []byte("/usr/bin/lightning-matrixx\x00")}
		}, []string{"--out", fresh()}, term.ExitFailure, "no Lightning"},
		{"missing memory.stat key", func(w *world) {
			w.cgroup[scopePath+"/memory.stat"] = &fstest.MapFile{Data: []byte("anon 1\n")}
		}, []string{"--out", fresh()}, term.ExitFailure, "memory.stat"},
		{"not a regular file", func(w *world) {
			w.proc[lightPID+"/smaps_rollup"] = &fstest.MapFile{Mode: os.ModeNamedPipe}
		}, []string{"--out", fresh()}, term.ExitFailure, "not a regular file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			if tc.world != nil {
				tc.world(w)
			}
			r := sampleCLI(t.Context(), w, newStepClock(), tc.args...)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.says) || r.stdout != "" {
				t.Fatalf("%+v, want exit %d saying %q", r, tc.code, tc.says)
			}
		})
	}
}

// LG11, LG15: a /proc or cgroup file the sampler cannot read as it expects is an error naming
// it, before any row.
func TestLG15UnreadableFiles(t *testing.T) {
	cases := []struct {
		name  string
		world func(w *world)
		says  string
	}{
		{"no cgroup v2 line", func(w *world) {
			w.proc[lightPID+"/cgroup"] = &fstest.MapFile{Data: []byte("1:name=x:/\n")}
		}, "no cgroup v2 line"},
		{"not a stat line", func(w *world) {
			w.proc[lightPID+"/stat"] = &fstest.MapFile{Data: []byte("4242 nothing\n")}
		}, "not a stat line"},
		{"short stat line", func(w *world) {
			w.proc[lightPID+"/stat"] = &fstest.MapFile{Data: []byte("4242 (lightning-matri) S 1 2\n")}
		}, "too few fields"},
		{"no memory.current", func(w *world) { delete(w.cgroup, scopePath+"/memory.current") }, "memory.current"},
		{"no cpu.stat", func(w *world) { delete(w.cgroup, scopePath+"/cpu.stat") }, "cpu.stat"},
		{"no usage_usec", func(w *world) {
			w.cgroup[scopePath+"/cpu.stat"] = &fstest.MapFile{Data: []byte("user_usec 1\n")}
		}, "usage_usec"},
		{"no memory.stat", func(w *world) { delete(w.cgroup, scopePath+"/memory.stat") }, "memory.stat"},
		{"not a number", func(w *world) {
			w.proc[lightPID+"/smaps_rollup"] = &fstest.MapFile{Data: []byte("Pss: lots kB\n")}
		}, "not a number"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld()
			tc.world(w)
			out := filepath.Join(t.TempDir(), "s.csv")
			r := sampleCLI(t.Context(), w, newStepClock(), "--out", out)
			if r.code != term.ExitFailure || !strings.Contains(r.stderr, tc.says) {
				t.Fatalf("%+v, want a failure saying %q", r, tc.says)
			}
			if _, err := os.Stat(out); err == nil {
				t.Fatalf("a refused sampling left %s", out)
			}
		})
	}
}

// LG14: a file of Lightning's gone between rows is its end, after the rows written.
func TestLG14FileGoneAfterRows(t *testing.T) {
	w := newWorld()
	c := newStepClock()
	sleeps := 0
	c.onSleep = func() {
		sleeps++
		if sleeps == 2 {
			delete(w.proc, lightPID+"/smaps_rollup")
		}
	}
	out := filepath.Join(t.TempDir(), "s.csv")
	r := sampleCLI(t.Context(), w, c, "--out", out)
	if r.code != term.ExitFailure || !strings.Contains(r.stderr, "ended after 2 rows") {
		t.Fatalf("%+v", r)
	}
}

// LG9: a tally file whose folder is gone cannot be written.
func TestWriteTallyFailsWithoutItsFolder(t *testing.T) {
	if err := WriteTally(filepath.Join(t.TempDir(), "gone", "t.json"), Tally{}); err == nil {
		t.Fatal("WriteTally wrote into a folder that does not exist")
	}
}

// ReadTally is WriteTally's reader: absent is false, a file that is not a tally an error.
func TestReadTallyRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "t.json")
	if _, ok, err := ReadTally(file); ok || err != nil {
		t.Fatalf("absent: %v %v", ok, err)
	}
	want := Tally{Made: map[string]int64{KindPing: 2}, Extra: map[string]int64{}, Units: map[string]int64{PatternPings: 2}}
	if err := WriteTally(file, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := ReadTally(file)
	if !ok || err != nil || got.Made[KindPing] != 2 || got.Units[PatternPings] != 2 {
		t.Fatalf("read back %+v %v %v", got, ok, err)
	}
}
