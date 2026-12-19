package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// In JSON mode semgrep writes the cause of an abnormal exit into the report's errors, and with
// --quiet stderr is usually empty, so a gate that judges the exit status itself prints
// "semgrep failed (exit 2)" with no cause (issue #706). The fixtures are the defect (a >= 2
// comparison printing stderr), its other spellings (the status on the right, a --json-output
// file in either form, a switch on the status, a copy into a variable by definition and by
// declaration, through a pointer and parentheses in a tagless switch), and the clean forms (the
// status handed to semgrepreport.ExitError or carried in a literal, semgrep in text mode,
// another program, another type's Code field, the owner's own comparison).
func TestSemgrepExitJudged(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "semgrepexit")
	analysistest.Run(t, root, SemgrepExitJudged, "fix/qa/internal/semgrepreport", "fix/qa/badexit", "fix/qa/goodexit")
}
