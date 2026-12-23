package changed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/specbugs"
)

// Every bug tag in deviations.json names a row of SPEC-qa-changed.md's bug table, and never a row
// the spec keeps (issue #629): the replay's deviations and the spec's numbering cannot drift apart.
func TestEveryDeviationTagNamesARowTheSpecFixes(t *testing.T) {
	deviations := map[string]deviation{}
	readJSON(t, "testdata/deviations.json", &deviations)
	rows, err := specbugs.Read(os.DirFS(filepath.Join("..", "..", "..")), "SPEC-qa-changed.md")
	if err != nil {
		t.Fatal(err)
	}
	tags := map[string][]string{}
	for name, d := range deviations {
		tags[name] = d.Bugs
	}
	for _, problem := range specbugs.Check(rows, tags) {
		t.Error(problem)
	}
}
