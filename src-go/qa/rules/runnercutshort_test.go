package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

// The kit's runner has the same Result, and a method that answers for both verdicts, CutShort. The
// bad fixture is a run of the kit's read by its status with neither, and each way of asking CutShort
// without acting on it before the status is read; the good one leaves first when a run was cut short.
func TestRunnerVerdictDroppedReadsCutShort(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "runnerverdictdropped")
	analysistest.Run(t, root, RunnerVerdictDropped, "fix/qa/badcutshort", "fix/qa/goodcutshort")
}

// Every other rule that knows the qa module's runner by its package knows the kit's too: each reports
// its own defect in a package that imports the kit's runner.
func TestRunnerRulesKnowTheKitsRunner(t *testing.T) {
	for _, c := range []struct {
		root, pkg string
		rule      *analysis.Analyzer
	}{
		{"runnerverdict", "fix/qa/badkit", RunnerVerdictInStatus},
		{"semgrepexit", "fix/qa/badkit", SemgrepExitJudged},
		{"qagittree", "fix/qa/badkitsuite", QAGitTree},
	} {
		analysistest.Run(t, filepath.Join(analysistest.TestData(), c.root), c.rule, c.pkg)
	}
}
