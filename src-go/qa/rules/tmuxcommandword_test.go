package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A replayed word ending in `;` ended tmux's new-session, and the words after it ran as tmux
// commands, run-shell among them (Plan 00266 security review, finding 2).
func TestTmuxCommandWord(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), TmuxCommandWord,
		"fix/word/internal/tmuxccy", "fix/word/badword")
}
