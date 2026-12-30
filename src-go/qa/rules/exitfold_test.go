package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A probe read from its exit status alone, where any non-zero status is taken as the negative
// answer although the command carrying the probe can fail with the same status (issue #719:
// sysupdate's userTool ran `command -v` through sudo and a login shell, and any non-zero exit,
// sudo's own included, printed "not installed, skipping"). The fixtures are the originating
// shape, a negative constant returned, the negated test with the answer after it, a skipped loop
// turn, a success test with no other path, a switch case, an || and a claim that falls through:
// red; the exit returned as an error, a stated default that is not a negative answer, a warning
// for the faults only, a second test on the probe's stderr, the probe handed on: clean. The
// beyond package keeps the shapes the rule does not judge (an exact code, a test outside an if).
func TestExitFoldedToAbsence(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "exitfold")
	analysistest.Run(t, root, ExitFoldedToAbsence, "fix/internal/badexit", "fix/internal/goodexit", "fix/internal/beyondexit")
}
