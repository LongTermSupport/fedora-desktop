package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The qa runner keeps two verdicts of its own beside a command's exit status: TimedOut (the
// deadline passed and the process group was killed) and Leftover (the command ended but a process
// it started held its output, and the runner killed it; "A caller treats it as a failure of the
// command"). Code that reads the status alone takes a run the runner cut short for the command's
// own exit (issue #718: qa-go-vuln printed GO-VULN-OK for a leftover run with code 0). The
// fixtures are the defect (Code read with neither verdict), its other spellings (one verdict
// only, a switch on Code, Code read off a call, off a struct field) and the clean forms (both
// verdicts read, the Result handed on whole, a test file).
func TestRunnerVerdictDropped(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "runnerverdictdropped")
	analysistest.Run(t, root, RunnerVerdictDropped, "fix/qa/badverdict", "fix/qa/goodverdict")
}
