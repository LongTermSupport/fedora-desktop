package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A call with more than one kind of error, whose failure branch says "not there" for all of them
// (Plan 00266, conversation: transcript.For's unreadable transcript was reported as an absent one,
// so RepairLauncher could pick the other launcher). The fixtures are the originating shape, the
// claim in a constant, a claim printed beside the cause, and the clean forms: the error told
// (errors.Is, errors.As, os.IsNotExist), a message that claims nothing, and exec.LookPath, whose
// only errors mean the program cannot be run from PATH.
func TestErrorFoldedToAbsence(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "foldabsence")
	analysistest.Run(t, root, ErrorFoldedToAbsence, "fix/internal/badfold", "fix/internal/goodfold", "fix/internal/beyondfold")
}
