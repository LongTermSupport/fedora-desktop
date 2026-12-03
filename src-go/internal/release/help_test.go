package release_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/release"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Every command answers --help (or -h) with the usage on stdout and exit 0, before its flags
// are parsed or git or GitHub is asked anything; so does release-plan itself.
func TestEveryCommandAnswersHelp(t *testing.T) {
	paths := append([][]string{nil}, release.HelpVerbs()...)
	for _, verb := range paths {
		for _, flag := range []string{"--help", "-h"} {
			h := newHarness()
			code := h.run(append(slices.Clone(verb), flag)...)
			name := "release-plan"
			if len(verb) > 0 {
				name = "release-plan " + verb[len(verb)-1]
			}
			if code != term.ExitOK || !strings.Contains(h.out.String(), name) || h.errOut.Len() != 0 {
				t.Errorf("%v %s: exit %d stdout %q stderr %q", verb, flag, code, h.out.String(), h.errOut.String())
			}
			if len(h.git.asked) != 0 || len(h.pulls.asked) != 0 || len(h.pulls.mergedAsked) != 0 || h.files.wrote {
				t.Errorf("%v %s acted: git %q pulls %q", verb, flag, h.git.asked, h.pulls.asked)
			}
		}
	}
}

// The help list is the command table.
func TestHelpVerbsAreTheCommandTable(t *testing.T) {
	want := [][]string{{"decide"}, {"prepare"}, {"notes"}}
	if got := release.HelpVerbs(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("HelpVerbs() = %q, want %q", got, want)
	}
}
