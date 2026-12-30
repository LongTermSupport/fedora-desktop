package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A timeout that kills one process group reaches only that group: a command the first command
// started in a group or session of its own outlives it (issue 610, where qa-changed's timeout
// left go-qa running). Process-group control is therefore the runner's alone, where one reaper
// ends the whole tree. The fixtures are the group kills, the own group, own session and joined
// group, and the two session and group calls outside the runner, beside the runner itself and a
// kill of one process and a liveness probe, which are clean.
func TestGroupKillSeam(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "groupkillseam")
	analysistest.Run(t, root, GroupKillSeam, "fix/internal/badgroup", "fix/qa/internal/proc")
}
