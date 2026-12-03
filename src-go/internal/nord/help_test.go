package nord

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// E1: every command answers --help (or -h) after its name with the usage on stdout and exit 0,
// before its options and names are read, and runs nothing.
func TestEveryCommandAnswersHelp(t *testing.T) {
	for _, verb := range HelpVerbs() {
		for _, flag := range []string{"--help", "-h"} {
			w := newWorld(t)
			wantCode(t, w.run(append(slices.Clone(verb), flag)...), term.ExitOK)
			if !strings.Contains(w.stdout.String(), verb[len(verb)-1]) || w.stderr.Len() != 0 || len(w.fake.Calls()) != 0 {
				t.Errorf("%v %s: stdout %q stderr %q calls %d", verb, flag, w.stdout.String(), w.stderr.String(), len(w.fake.Calls()))
			}
		}
	}
}

// The help list is the dispatch table, every command of it.
func TestHelpVerbsAreTheDispatchTable(t *testing.T) {
	got := make([]string, 0, len(HelpVerbs()))
	for _, v := range HelpVerbs() {
		got = append(got, strings.Join(v, " "))
	}
	if want := slices.Sorted(maps.Keys(commands)); !slices.Equal(got, want) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}
