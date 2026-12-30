package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A runner's own verdict written into a child's exit status is read by a caller with the
// child's meaning (issue #713: qa-changed's runCmd made a leftover process Code 1, semgrep's
// "findings", and a clean report passed). The fixtures are the defect, its other spellings (an
// op-assignment, ++, a built result, a local, a 0 for a leftover, an ordered read of the -1 a
// kill leaves), src-go's shapes of the search's findings (metadeploy's default 0 and 127, the
// status line's -1 sentinel, vmtest's 124 and its harness's 1 through a function of the same
// package, a status passed straight on, another package's status function), the clean forms
// (the verdict carried beside the status, a 0 where the runner reported no error, a
// signal-derived status, an exact read), qa-lock's exit edge at the red commit (its own exits
// beside the child's status flagged, a refusal of its own in a function that holds none spared),
// the shapes that reach os.Exit and are flagged all the same (edgerun and edgereach: an edge that
// holds the child's status itself or through another function, a function another caller reads or
// is handed, a method an interface can reach, one whose result the edge's last call can read),
// and the forms left out, each with its reason.
func TestRunnerVerdictInStatus(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "runnerverdict")
	analysistest.Run(t, root, RunnerVerdictInStatus,
		"fix/qa/internal/proc", "fix/qa/badverdict", "fix/qa/goodverdict", "fix/qa/cmd/edgelock", "fix/qa/cmd/edgerun", "fix/qa/cmd/edgereach",
		"fix/internal/statuslib", "fix/internal/badstatus", "fix/internal/goodstatus", "fix/internal/leftverdict")
}
