package teams

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// readSpy is a stdin that records being read: asking for help must never read stdin.
type readSpy struct{ read bool }

func (r *readSpy) Read([]byte) (int, error) {
	r.read = true
	return 0, fs.ErrClosed
}

// files is every path under root, so a test can see a run write nothing.
func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out = append(out, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Asking for help is help (the help detector, internal/helpcheck): every verb the dispatcher
// routes, given --help or -h, prints its usage naming it on stdout and exits 0, before any
// parser or precondition runs: with CCY installed or not, nothing run, no stdin read, nothing
// written.
func TestEveryVerbAnswersHelpWithItsUsageAndDoesNothing(t *testing.T) {
	for _, verb := range HelpVerbs() {
		for _, flag := range []string{"--help", "-h"} {
			for _, installed := range []bool{true, false} {
				h := newHarness(t)
				if !installed {
					h.app.CcyLib = filepath.Join(t.TempDir(), "absent")
				}
				spy := &readSpy{}
				h.app.Stdin = spy
				before := files(t, h.Root)
				args := append(slices.Clone(verb), flag)
				code := h.app.Run(args)
				name := verb[len(verb)-1]
				switch {
				case code != term.ExitOK:
					t.Errorf("%q (ccy installed %v): exit %d, stderr %q", args, installed, code, h.ErrOut.String())
				case !strings.Contains(h.Out.String(), name):
					t.Errorf("%q: stdout does not name %q: %q", args, name, h.Out.String())
				case len(h.Fake.Calls()) != 0:
					t.Errorf("%q: ran %v", args, h.Fake.Calls())
				case spy.read:
					t.Errorf("%q: read stdin", args)
				case !slices.Equal(before, files(t, h.Root)):
					t.Errorf("%q: wrote %v", args, files(t, h.Root))
				}
			}
		}
	}
}

// HelpVerbs is every verb path the dispatcher routes, the nested ones included.
func TestHelpVerbsListsTheNestedVerbs(t *testing.T) {
	verbs := HelpVerbs()
	for _, want := range [][]string{
		{"create"},
		{"rename"},
		{"choose-seat"},
		{"describe-seats"},
		{"apply"},
		{"system"},
		{"seats", "conversation"},
		{"seats", "add"},
		{"seats", "renew"},
		{"seats", "model"},
		{"seats", "sweep"},
		{"seats", "abandon"},
		{"seats", "units", "print"},
		{"internal", "restart-args"},
		{"internal", "seat-check"},
		{"internal", "seat-take"},
		{"internal", "checkout-pin", "compose"},
		{"internal", "checkout-pin", "dockerfile"},
		{"internal", "checkout-pin", "compose-files"},
		{"session", "add"},
		{"session", "repair"},
	} {
		if !slices.ContainsFunc(verbs, func(v []string) bool { return slices.Equal(v, want) }) {
			t.Errorf("HelpVerbs lacks %q", want)
		}
	}
}

// A --help after a verb's operands is help too: `rename alpha --help` never sets a display name
// "--help", and `seats conversation alpha --help` never reads it as a team.
func TestAHelpAfterOperandsIsHelp(t *testing.T) {
	for _, args := range [][]string{{"rename", "alpha", "--help"}, {"seats", "conversation", "alpha", "--help"}, {"remove", "alpha", "-h"}} {
		h := newHarness(t)
		before := files(t, h.Root)
		if code := h.app.Run(args); code != term.ExitOK || !strings.Contains(h.Out.String(), "ccy-teams "+args[0]) {
			t.Fatalf("%q: exit %d stdout %q stderr %q", args, code, h.Out.String(), h.ErrOut.String())
		}
		if len(h.Fake.Calls()) != 0 || !slices.Equal(before, files(t, h.Root)) {
			t.Fatalf("%q acted: ran %v", args, h.Fake.Calls())
		}
	}
}

// Help on a verb comes after "--" no more: a "--help" past it is an argument of what the verb
// runs, never a request for help.
func TestAHelpPastTheSeparatorIsNotHelp(t *testing.T) {
	h := newHarness(t)
	code := h.app.Run([]string{"internal", "seat-resume", "1@alpha", "--", "--help"})
	if code == term.ExitOK && strings.Contains(h.Out.String(), "Usage:") {
		t.Fatalf("a --help after -- was taken as help: %q", h.Out.String())
	}
}

// The board's flags ask for help too: `--list --help` prints the usage and exits 0, nothing run.
func TestBoardFlagsAnswerHelp(t *testing.T) {
	for _, flag := range []string{"-l", "--list", subGraph} {
		h := newHarness(t)
		if code := h.app.Run([]string{flag, "--help"}); code != term.ExitOK || !strings.Contains(h.Out.String(), "--list") {
			t.Errorf("%s --help: exit %d, stdout %q, stderr %q", flag, code, h.Out.String(), h.ErrOut.String())
		}
	}
}
