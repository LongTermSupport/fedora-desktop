package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// claude is started on the host only behind the approval check (Plan 00266 Task A.7). The
// fixtures are the defect (cc-claude's exec with no check), the name spelt through a constant,
// a check made after the command is built, and the clean form beside them; a test file is not
// judged.
func TestClaudeStartUnpinned(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "claudestart")
	analysistest.Run(t, root, ClaudeStartUnpinned, "fix/internal/ccclaude")
}
