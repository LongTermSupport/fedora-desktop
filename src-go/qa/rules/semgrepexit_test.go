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
// declaration, through a pointer and parentheses in a tagless switch), the forms the conformance
// review found silent (a local helper, slices.Contains, a map lookup, a package-level function
// literal, an argv in a package-level variable, a literal's field, a return, a write, a test
// file, a comparison inside semgrepreport), and the clean forms (the status handed to
// semgrepreport.ExitError or NonzeroExitError, or formatted by fmt.Errorf, semgrep in text mode,
// another program, another type's Code field, a literal carrying the status where the judge
// returned that result's failure or under its TimedOut; badexit/branches.go holds the neighbours
// of that last shape, which stay flagged). badexit/notcaught.go holds the forms referred to the
// owner (an embedding struct, a constant path, another package's argv), silent by record.
func TestSemgrepExitJudged(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "semgrepexit")
	analysistest.Run(t, root, SemgrepExitJudged, "fix/qa/internal/semgrepreport", "fix/qa/badexit", "fix/qa/goodexit")
}
