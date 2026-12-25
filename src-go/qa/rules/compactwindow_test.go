package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The auto-compact window variable is named only in package compactwindow, which decides
// whether a launch exports it (lts-agentic-ccy issue 119). The fixtures are the three launchers'
// spellings of the defect (cc-claude's name and default constants, ccc's argv entry built from
// them, a literal entry) and the ways round them (the name spelt in pieces, a getenv of the
// literal name), beside the clean forms (the decision's own Export, a use of compactwindow.Var
// alone), the exempt package itself and a test file.
func TestCompactWindowFixed(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), CompactWindowFixed,
		"fix/internal/badwindow", "fix/internal/compactwindow")
}
