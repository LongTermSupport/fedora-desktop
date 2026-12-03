package loadgen

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The help detector's class (internal/helpcheck): every verb with --help or -h prints the usage
// on stdout and exits 0, running nothing, whatever else the line holds.
func TestEveryVerbAnswersAskingForHelp(t *testing.T) {
	c := newStepClock()
	missing := filepath.Join(t.TempDir(), "missing")
	verbs := HelpVerbs()
	if len(verbs) != len(verbRuns) {
		t.Fatalf("HelpVerbs lists %d verbs, the dispatch has %d", len(verbs), len(verbRuns))
	}
	for _, words := range verbs {
		for _, flag := range []string{"--help", "-h"} {
			for _, args := range [][]string{
				append(slices.Clone(words), flag),
				append(slices.Clone(words), "--dir", missing, "--registration-key-file", missing, "--pings", "1", flag),
			} {
				if r := cli(t.Context(), c, args...); r.code != term.ExitOK || r.stdout != Usage || r.stderr != "" {
					t.Errorf("%q: %+v", args, r)
				}
			}
		}
	}
}

// teamchat-loadgen --help, -h and help are the usage on stdout.
func TestTheCommandAnswersAskingForHelp(t *testing.T) {
	c := newStepClock()
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		if r := cli(t.Context(), c, args...); r.code != term.ExitOK || r.stdout != Usage || r.stderr != "" {
			t.Errorf("%q: %+v", args, r)
		}
	}
}
