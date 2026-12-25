package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// semgrep qualifies a finding's check_id with the dotted directory of its --config path, so the
// raw value names the rule differently on every machine and invocation (issue #646: qa-changed
// printed home.runner.work.fedora-desktop.fedora-desktop..semgrep.<rule>). The fixtures are the
// defect (the shared Result's field printed), its other spellings (a second struct decoding the
// key, with a tag option or by a tagless field name json folds onto it, read through a pointer
// or an embedded struct, a map index), a read inside the owning package outside its one
// accessor, and the clean forms (the accessor, a fake building a result, a field of that name
// with another key, the string used as a map key in a literal or a write).
func TestSemgrepCheckID(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "semgrepcheckid")
	analysistest.Run(t, root, SemgrepCheckID, "fix/qa/internal/semgrepreport", "fix/qa/badcheckid", "fix/qa/goodcheckid")
}
