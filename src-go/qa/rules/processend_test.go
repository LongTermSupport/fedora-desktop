package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A process that ends takes its files under /proc with it, and a read then fails in one of two
// ways: the path is not there, or the process is not (ESRCH). The fixtures are a caller that asks
// for the first alone, over each way the read and the question can be written, and the sound
// forms: both asked, a helper that asks both, a reader that turns one into the other, and files
// under /proc that belong to no process.
func TestProcessEnd(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "processend")
	analysistest.Run(t, root, ProcessEnd, "fix/internal/procread", "fix/internal/badend", "fix/internal/goodend")
}
