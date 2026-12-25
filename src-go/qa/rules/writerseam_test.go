package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A function handed on as a file writer replaces the file whole (fedora-desktop#554):
// qa-private-names wired its Env.WriteFile to os.WriteFile, and the term list in the git common
// directory, which every work tree's pre-commit rewrites, was torn by two runs truncating and
// writing at once. The fixtures are the defect (a named writer wired into a struct field), the
// other in-place creates (os.Create, OpenFile with O_TRUNC, an os.Root's WriteFile), a writer
// passed as an argument, assigned to a variable, a function literal handed on, a method value, a
// helper of the package and one of another package (a fact); and the clean forms (a sibling
// renamed over the target, an exclusive create, OpenFile without O_TRUNC (an append), an
// in-place writer only called, never handed on, a function literal called at once, a test).
func TestWriterSeamInPlace(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "writerseam")
	analysistest.Run(t, root, WriterSeamInPlace, "fix/internal/seamio", "fix/internal/badseam", "fix/internal/goodseam")
}
