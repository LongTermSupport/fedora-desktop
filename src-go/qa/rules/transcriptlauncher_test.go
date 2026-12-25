package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A transcript directory is asked of the record that says which launcher ran the session or the
// seat. The fixtures are the defect (SeatRan and TranscriptOf naming ccy's directory for every
// seat, so a host cc seat's conversation was never found, issue #448) in its constant and literal
// forms, the other launcher named the same way, the clean forms beside them (the record's prefix,
// a launcher handed in), the owner naming one, and a test file.
func TestTranscriptLauncher(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "transcriptlauncher")
	analysistest.Run(t, root, TranscriptLauncher,
		"fix/internal/teamchat/transcript", "fix/internal/conversation", "fix/internal/sessions")
}
