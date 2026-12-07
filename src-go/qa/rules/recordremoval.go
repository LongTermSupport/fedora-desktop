package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// The registry's two removals of a session record.
const (
	registryRemoveSession = "RemoveSession"
	registryRemoveFile    = "RemoveFile"
)

const recordRemovedFix = "session record removed outside the seams that end a session for good (project_record_removed_off_end): " +
	"a close, a stop or a restart keeps the record so the session can be restored; remove it only in End, forget, " +
	"the bus's end of a returned launcher or a close asked to retire (the recordRemovers table)"

// recordRemovers are the declarations outside internal/registry that may remove a session record
// (project_record_removed_off_end): each ends a session for good, on a person's word or because
// its launcher returned. fn is "func" or "Type.method"; a closure is judged by its declaration.
var recordRemovers = []allowance{
	{pkg: "internal/sessions", fn: "App.confirmEnd", reason: "End (Ctrl-X): the session is killed and ended for good, on a person's yes"},
	{pkg: "internal/sessions", fn: "App.forget", reason: "ccy-sessions forget: a person removes a record by name, refused for a live session"},
	{pkg: "internal/teams", fn: "newLaunch", reason: "bus-disconnected's end of a session whose launcher returned with a status: the trampoline's twin, which removes the record of a run that is over"},
	{pkg: "internal/sessclose", fn: "Closer.retire", reason: "a close asked to retire the session (Target.Retire): End's removal, said in the close's note"},
}

// RecordRemovedOffEnd holds the removal of a session record to the seams that end a session for
// good.
var RecordRemovedOffEnd = newRecordRemovedOffEnd(recordRemovers)

func newRecordRemovedOffEnd(allow []allowance) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "project_record_removed_off_end",
		Doc: `project_record_removed_off_end flags, in the non-test files of every package but
internal/registry, a use of internal/registry's Store.RemoveSession or Store.RemoveFile (a call, a
method value, a method expression) in a declaration the recordRemovers table of the rules package
does not name. A closure is judged by the declaration it is in.

A session record is what ccy-sessions restore, the boot restore and a seat's holding read to
bring a session back. A close (ccy --stop, ccy-sessions' Close, ccy-teams shutdown and restart)
is meant to leave the session resumable; its fallback when the session was not ready at its
bound, or still ran after /exit, was End's own stop, which killed the tmux session and removed
the record, so a seat closed for a restart could not be restored ("no session record named ...",
fedora-desktop#525).

Not flagged: the table's declarations (End, forget, the bus's end of a returned launcher, a
close asked to retire); internal/registry itself; another package's removal; a test file.

Not caught: a record file removed by os.Remove or fsx (project_record_file_by_name keeps the
registry directory's paths in the registry); a removal reached through an interface.

How to fix: keep the record. Where the session is really ended for good on a person's word,
do it in one of the table's seams, or add a row with its reason.`,
		Run: perPass(func(pass *analysis.Pass) {
			runRecordRemovedOffEnd(pass, allow)
		}),
		ResultType: noResultType,
	}
}

func runRecordRemovedOffEnd(pass *analysis.Pass, allow []allowance) {
	if ownedBy(pass.Pkg.Path(), registryPkg) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if allowedIn(pass, funcName(decl), allow) {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				sel, isSel := n.(*ast.SelectorExpr)
				if !isSel {
					return true
				}
				f, isFunc := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
				if isFunc && (isRegistryStoreMethod(f, registryRemoveSession) || isRegistryStoreMethod(f, registryRemoveFile)) {
					pass.Reportf(sel.Pos(), "%s", recordRemovedFix)
				}
				return true
			})
		}
	}
}
