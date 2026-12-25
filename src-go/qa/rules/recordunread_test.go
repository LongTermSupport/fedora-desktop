package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A record that carries a failure is no answer until the failure is asked for (issue #762).
func TestRecordFailureUnread(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "recordunread")
	analysistest.Run(t, root, RecordFailureUnread, "fix/internal/badunread", "fix/internal/goodunread")
}
