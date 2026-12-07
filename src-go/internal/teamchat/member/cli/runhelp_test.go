package cli

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// Issue 533: help run says that a session resumes its recorded conversation only with
// --resume-recorded, that a launcher wanting the session unit's behaviour passes it, and that
// a launch with the flag and nothing to resume still starts, saying so on stderr.
func TestHelpOfRunSaysResumeIsOnlyWithResumeRecorded(t *testing.T) {
	var w world
	if w.run(digest, "help", "run") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	const want = "    --resume-recorded: resume the conversation the seat recorded last (claude --resume <id>). " +
		"Without it every launch starts a fresh conversation: run never resumes on its own. " +
		"A launcher that should behave as the session unit does (which passes it) must pass it too. " +
		"When no usable record or transcript is found the session still starts, fresh, " +
		"and one line on stderr says so and why (keeper.log has the same reason)\n"
	if help := w.out.String(); !strings.Contains(help, want) {
		t.Errorf("help run does not hold\n%s\nit says:\n%s", want, help)
	}
}
