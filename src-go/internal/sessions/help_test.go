package sessions

import (
	"slices"
	"strings"
	"testing"
)

// Every verb the dispatcher routes answers --help (or -h) with the usage on stdout and exit 0,
// before the CCY install guard or the verb's own parser runs, and runs nothing.
func TestEveryVerbAnswersHelpBeforeAnyGuard(t *testing.T) {
	verbs := HelpVerbs()
	if len(verbs) == 0 {
		t.Fatal("HelpVerbs lists no verbs")
	}
	for _, verb := range verbs {
		for _, flag := range []string{"--help", "-h"} {
			h := newHarness(t)
			h.env["CCY_LIB"] = "/nonexistent" // the guard would refuse: help must come first
			before := len(h.ran())
			exitCodeIs(t, h.run(append(slices.Clone(verb), flag)...), 0, h)
			name := verb[len(verb)-1]
			contains(t, strings.Join(verb, " ")+" "+flag, h.stdout(), "ccy-sessions "+name)
			if h.stderr() != "" {
				t.Errorf("%v %s writes nothing to stderr: %q", verb, flag, h.stderr())
			}
			if ran := h.ran(); len(ran) != before {
				t.Errorf("%v %s runs nothing: %q", verb, flag, ran[before:])
			}
		}
	}
}

// The help list is the dispatch table: each listed verb is one the command routes.
func TestHelpVerbsAreTheRoutedVerbs(t *testing.T) {
	want := [][]string{
		{"notify"},
		{"reboot"},
		{"restore"},
		{"set-going"},
		{"verify-restore"},
		{"declare"},
		{"wind-down"},
		{"forget"},
		{"retire-conversation"},
	}
	if got := HelpVerbs(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}
