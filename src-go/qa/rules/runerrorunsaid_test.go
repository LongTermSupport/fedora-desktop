package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A command's run whose error can be set, where the path ends in an answer and that error is
// neither returned, tested for its kind, nor said (issue #762).
func TestRunErrorUnsaid(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "runerrorunsaid")
	analysistest.Run(t, root, RunErrorUnsaid, "fix/internal/badunsaid", "fix/internal/goodunsaid")
}
