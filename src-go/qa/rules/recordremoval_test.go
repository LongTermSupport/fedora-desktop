package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A session record is removed only where a session is ended for good (fedora-desktop#525): a
// close meant to keep a session resumable fell back to End's removal when its kill fired, so the
// restore found no record. The fixtures are the defect (a close's fallback stop removing the
// record), the other spellings (RemoveFile, a method value, a method expression, a closure inside
// a function the table does not name, the same function name in a package the table does not
// name), the clean forms (the table's End, forget, bus end and retire, the registry itself,
// another package's RemoveSession, tests). The root is recordfile's, whose registry stands in.
func TestRecordRemovedOffEnd(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "recordfile")
	analysistest.Run(t, root, newRecordRemovedOffEnd(recordRemovers),
		"fix/internal/registry", "fix/internal/sessclose", "fix/internal/sessions",
		"fix/internal/teams", "fix/internal/badrecordremoval")
}

func TestEveryRecordRemoverHasAReason(t *testing.T) {
	for _, a := range recordRemovers {
		if a.reason == "" || a.pkg == "" || a.fn == "" {
			t.Errorf("allowance %+v needs a package, a function and a reason", a)
		}
	}
}
