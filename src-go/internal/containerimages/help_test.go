package containerimages

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Every verb path the dispatcher routes, the old-range subcommands included, answers --help (or
// -h) with the usage on stdout and exit 0, before its arguments are read or an engine is asked:
// `before --help` is not a repository. Nothing runs.
func TestEveryVerbAnswersHelp(t *testing.T) {
	for _, verb := range HelpVerbs() {
		for _, flag := range []string{"--help", "-h"} {
			w := newWorld(t)
			code := w.run(append(slices.Clone(verb), flag)...)
			if code != term.ExitOK || !strings.Contains(w.out.String(), strings.Join(verb, " ")) || w.err.Len() != 0 {
				t.Errorf("%v %s: exit %d stdout %q stderr %q", verb, flag, code, w.out.String(), w.err.String())
			}
			if calls := w.fake.Calls(); len(calls) != 0 {
				t.Errorf("%v %s ran %v", verb, flag, calls)
			}
		}
	}
	// The engine flag before a verb that takes it is still the same verb.
	w := newWorld(t)
	if code := w.run("--engine", "podman", "before", "--help"); code != term.ExitOK || !strings.Contains(w.out.String(), "before") {
		t.Errorf("--engine podman before --help: exit %d stdout %q stderr %q", code, w.out.String(), w.err.String())
	}
	// Help asked after the engine flag alone, with no verb, is the command's usage.
	w = newWorld(t)
	if code := w.run("--engine", "podman", "--help"); code != term.ExitOK || !strings.Contains(w.out.String(), "container-images") || len(w.fake.Calls()) != 0 {
		t.Errorf("--engine podman --help: exit %d stdout %q stderr %q", code, w.out.String(), w.err.String())
	}
}

// The help list is the dispatch tables: the verbs, and old-range's subcommands.
func TestHelpVerbsAreTheDispatchTables(t *testing.T) {
	want := [][]string{
		{"prune"},
		{"before"},
		{"replaced"},
		{"stale"},
		{"old-range"},
		{"old-range", "plan"},
		{"old-range", "remove"},
		{"old-range", "reown"},
		{"old-range", "scan"},
		{"old-range", "triage"},
	}
	if got := HelpVerbs(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}

// A verb the table does not route, or the engine flag before one that does not take it, is
// still the usage on stderr and exit 64, running nothing (a --help among them is help).
func TestAnUnroutedVerbIsAUsageError(t *testing.T) {
	for _, args := range [][]string{{"--engine", "podman", "prune"}, {"--engine"}, {"--engine", "podman"}} {
		w := newWorld(t)
		if code := w.run(args...); code != term.ExitUsage || !strings.Contains(w.err.String(), "usage: container-images") {
			t.Errorf("%v: exit %d stderr %q", args, code, w.err.String())
		}
		if calls := w.fake.Calls(); len(calls) != 0 {
			t.Errorf("%v ran %v", args, calls)
		}
	}
}
