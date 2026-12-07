package cli

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Issue 74: help work documents each action, what each flag sets, how a value is cleared, the
// forms of a next check, the record it prints, and that the open rows return at SessionStart.
func TestHelpOfWorkSaysEachAction(t *testing.T) {
	var w world
	if w.run(digest, "help", "work") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	help := w.out.String()
	for _, word := range []string{
		"teamchat work add|update|done|list",
		"add: opens a row", "update W<n>:", "done W<n>...:", "list:",
		"--what", "--owner", "--waits-on", "--next-check", "--link", "--status",
		"open, waiting or blocked", "an empty value clears", "+30m", "a work record",
		"SessionStart", "compaction",
	} {
		if !strings.Contains(help, word) {
			t.Errorf("help work does not say %q:\n%s", word, help)
		}
	}
}

// Issue 74: the actions and a row's id are checked as the line is parsed.
func TestWorkParses(t *testing.T) {
	for _, good := range [][]string{
		{"work", "list"},
		{"work", "add", "--what", "land it", "--link", "a", "--link", "b", "--next-check", "+30m"},
		{"work", "update", "W3", "--waits-on", ""},
		{"work", "done", "W3", "W4"},
		{"work", "add", "--what", "x", "--next-check", "2026-11-25T14:00:00Z", "--status", "waiting"},
	} {
		if _, err := Parse(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	for _, bad := range [][]string{
		{"work"},
		{"work", "drop"},
		{"work", "done", "3"},
		{"work", "add", "--status", "done"},
		{"work", "add", "--next-check", "soon"},
		{"work", "add", "--next-check", "+0s"},
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// Issue 74: a next check is a time, or + and a duration from now.
func TestParseNextCheck(t *testing.T) {
	const now = int64(1_000_000)
	for in, want := range map[string]int64{"+30m": now + 1_800_000, "+1h30m": now + 5_400_000, "1760000000000": 1760000000000, "2026-11-25T14:00:00Z": 1795615200000} {
		got, ok := ParseNextCheck(in, now)
		if !ok || got != want {
			t.Errorf("%s = %d %v, want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "+", "+-5m", "+0s", "+999999999h", "soon", "0"} {
		if _, ok := ParseNextCheck(in, now); ok {
			t.Errorf("%q read as a time", in)
		}
	}
}
