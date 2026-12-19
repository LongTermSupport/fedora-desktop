package all

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/gates"
)

// steppingTick is a timing clock that moves on by step at every reading. The test below counts
// two readings per gate (before and after) and one at each end of the run, so a change that
// reads the clock once more fails it on the arithmetic, not on a fault.
func steppingTick(step time.Duration) func() time.Time {
	at := time.Unix(5000, 0).UTC()
	return func() time.Time {
		now := at
		at = at.Add(step)
		return now
	}
}

// A run with a timing clock prints one line per gate, in run order, with the time that gate
// took, then the whole run's time: the lines that say where a CI run spends its time.
func TestEachGatePrintsHowLongItTookAndTheRunPrintsItsTotal(t *testing.T) {
	w := newWorld(t, smallTable)
	passing(w)
	env := w.env0()
	env.Tick = steppingTick(time.Minute)
	if code := Main(context.Background(), []string{"--root", w.root}, env); code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, w.errOut.String())
	}
	table, err := gates.Load(filepath.Join(w.root, "scripts", "qa-gates.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	want := make([]string, 0, len(table)+1)
	for _, gate := range table {
		want = append(want, "⏱ "+gate.Name+": 1m0s")
	}
	// The run's own reading at its start and end bracket every gate's two readings.
	total := time.Duration(2*len(table)+1) * time.Minute
	want = append(want, "⏱ qa-all: "+total.String()+" over "+strconv.Itoa(len(table))+" gates")
	got := stdoutLines(w.errOut.String())
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("stderr\n got %q\nwant %q", got, want)
	}
}

// A time is printed to the second: sub-second noise says nothing about a hot spot.
func TestAGateTimeIsRoundedToTheSecond(t *testing.T) {
	if got := gateTime(90*time.Second + 400*time.Millisecond); got != "1m30s" {
		t.Fatalf("got %q", got)
	}
	if got := gateTime(700 * time.Millisecond); got != "1s" {
		t.Fatalf("got %q", got)
	}
}
