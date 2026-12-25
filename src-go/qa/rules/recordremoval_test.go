package rules

import (
	"path/filepath"
	"slices"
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
// The table is fixtureRecordRemovers: the seams it names left with their trees, so the production
// table is empty and the fixtures keep the allowance itself proven.
func TestRecordRemovedOffEnd(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "recordfile")
	analysistest.Run(t, root, newRecordRemovedOffEnd(fixtureRecordRemovers),
		"fix/internal/registry", "fix/internal/sessclose", "fix/internal/sessions",
		"fix/internal/teams", "fix/internal/badrecordremoval")
}

// fixtureRecordRemovers are the seams the recordfile fixtures stand in for.
var fixtureRecordRemovers = []allowance{
	{pkg: "internal/sessions", fn: "App.confirmEnd", reason: "End (Ctrl-X): the session is killed and ended for good, on a person's yes"},
	{pkg: "internal/sessions", fn: "App.forget", reason: "ccy-sessions forget: a person removes a record by name, refused for a live session"},
	{pkg: "internal/teams", fn: "newLaunch", reason: "bus-disconnected's end of a session whose launcher returned with a status"},
	{pkg: "internal/sessclose", fn: "Closer.retire", reason: "a close asked to retire the session (Target.Retire)"},
}

func TestEveryRecordRemoverHasAReason(t *testing.T) {
	for _, a := range slices.Concat(recordRemovers, fixtureRecordRemovers) {
		if a.reason == "" || a.pkg == "" || a.fn == "" {
			t.Errorf("allowance %+v needs a package, a function and a reason", a)
		}
	}
}
