package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A read-only open through an os.Root waits for a FIFO's other end, so a container that puts a
// FIFO at a checkout name hangs an unattended restore (Plan 00266 security review 2, N1). The
// fixtures are the defect (Lstat then ReadFile), Open, a write-only OpenFile and flags held in a
// local; and the clean forms (O_NONBLOCK, O_RDWR, an exclusive create, Open("."), flags the body
// does not spell, a test).
func TestRootReadBlocks(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "rootreadblocks")
	analysistest.Run(t, root, RootReadBlocks, "fix/internal/badread", "fix/internal/goodread")
}
