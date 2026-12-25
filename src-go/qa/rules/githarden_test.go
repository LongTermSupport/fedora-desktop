package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A git command is built only by gitx's command, which runs it under the hardening. The fixtures
// are the defect (a gitx verb that builds its own, by the package constant and by the name
// spelled out), git started outside gitx under a constant of another package and from a
// function that merely shares the seam's name, and the clean forms beside them (the seam, a verb
// through it, another program, a test file, a Cmd type of another package).
func TestGitHarden(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "githarden")
	analysistest.Run(t, root, GitHarden, "fix/internal/gitx", "fix/internal/other", "fix/internal/clean", "fix/unpinned/internal/gitx", "fix/badremote/internal/gitx")
}
