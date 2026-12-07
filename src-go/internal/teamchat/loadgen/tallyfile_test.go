package loadgen

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func readTally(t *testing.T, file string) Tally {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var tally Tally
	if err := json.Unmarshal(data, &tally); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return tally
}

// LG9: --tally-file holds the tally so far, written before the first step and after each one, so
// the sampler reads cumulative counts while the run goes on.
func TestLG9TallyFileFollowsTheRun(t *testing.T) {
	c := newStepClock()
	dir := setupDir(t, c)
	file := filepath.Join(t.TempDir(), "tally.json")
	var seen []int64
	c.onSleep = func() {
		if _, err := os.Stat(file); err == nil {
			seen = append(seen, readTally(t, file).Units[PatternReports])
		}
	}
	r := cli(t.Context(), c, "run", "--dir", dir, "--reports", "3", "--for", "1h", "--tally-file", file)
	if r.code != term.ExitOK {
		t.Fatalf("run: %+v", r)
	}
	// The first unit is at the start, so the run waits only before the second and the third.
	if want := []int64{1, 2}; len(seen) != len(want) || seen[0] != 1 || seen[1] != 2 {
		t.Fatalf("the tally file at each wait: %v, want %v", seen, want)
	}
	final := readTally(t, file)
	if final.Units[PatternReports] != 3 || final.Made[KindReport] != 3 {
		t.Fatalf("the final tally file: %+v", final)
	}
	if got := tallyOf(t, r.stdout); got.Made[KindReport] != final.Made[KindReport] {
		t.Fatalf("stdout %+v and the file %+v differ", got, final)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the tally file's mode: %v %v", info, err)
	}
}

// LG9: a tally file that cannot be written stops the run before anything is sent.
func TestLG9UnwritableTallyFileStopsTheRun(t *testing.T) {
	c := newStepClock()
	dir := setupDir(t, c)
	file := filepath.Join(t.TempDir(), "no-such-dir", "tally.json")
	r := cli(t.Context(), c, "run", "--dir", dir, "--reports", "3", "--for", "1h", "--tally-file", file)
	if r.code != term.ExitFailure || tallyOf(t, r.stdout).Made[KindReport] != 0 {
		t.Fatalf("run with an unwritable tally file: %+v", r)
	}
}

// RunEach calls each before the first step and after every step; its error stops the run.
func TestRunEachStopsOnItsHooksError(t *testing.T) {
	c := newStepClock()
	team := labTeam(t, c, 2)
	g := newGen(t, team, c, Options{})
	calls := 0
	stop := errors.New("stop")
	err := RunEach(t.Context(), g, &listed{steps: []Step{{Kind: KindPing}, {Kind: KindPing}, {Kind: KindPing}}}, c, func() error {
		calls++
		if calls == 3 {
			return stop
		}
		return nil
	})
	if !errors.Is(err, stop) || calls != 3 || g.Tally().Made[KindPing] != 2 {
		t.Fatalf("RunEach: %v after %d calls, tally %+v", err, calls, g.Tally())
	}
}
