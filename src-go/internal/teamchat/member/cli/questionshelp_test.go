package cli

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Plan 00271 Task 2.4: help questions says what --digest posts (a matrix.to link per question,
// numbered parts never cut, a sent record per part), what it never posts, and its refusals.
func TestHelpOfQuestionsSaysWhatTheDigestPosts(t *testing.T) {
	var w world
	if w.run(digest, "help", "questions") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	help := w.out.String()
	for _, word := range []string{
		"https://matrix.to/#/", "numbered parts", "never cut", "a sent record per part",
		"nothing beyond the headline", "nothing waiting posts nothing", "10 body", "14 report-rate",
		`"open thread"`, "send_burst", "14 rate", "15 duplicate", "a refusal of any part posts nothing",
	} {
		if !strings.Contains(help, word) {
			t.Errorf("help questions does not say %q:\n%s", word, help)
		}
	}
}
