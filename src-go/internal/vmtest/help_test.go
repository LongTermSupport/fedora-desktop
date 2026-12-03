package vmtest

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// E1: every verb the dispatcher routes answers --help (or -h) with the usage on stdout and
// exit 0, before its parser runs, and runs nothing: `fetch --help` is not a key to fetch.
func TestE1EveryVerbAnswersHelp(t *testing.T) {
	for _, verb := range HelpVerbs() {
		for _, flag := range []string{"--help", "-h"} {
			k := newKit(t)
			k.wantCode(k.run(append(slices.Clone(verb), flag)...), term.ExitOK)
			name := verb[len(verb)-1]
			if !strings.Contains(k.out.String(), "vmtest "+name) || k.err.Len() != 0 || len(k.fake.Calls()) != 0 {
				t.Errorf("%v %s: calls %d stdout %q stderr %q", verb, flag, len(k.fake.Calls()), k.out.String(), k.err.String())
			}
		}
	}
}

// The help list is the dispatch table, every verb of it.
func TestHelpVerbsAreTheDispatchTable(t *testing.T) {
	got := make([]string, 0, len(HelpVerbs()))
	for _, v := range HelpVerbs() {
		got = append(got, strings.Join(v, " "))
	}
	if want := slices.Sorted(maps.Keys(commands)); !slices.Equal(got, want) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}
