package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// transcriptPkg owns the transcript directories: its Dir is the table of where each launcher
// (ccy, cc) keeps a session's transcripts.
const transcriptPkg = "internal/teamchat/transcript"

// launcherParam is the parameter name a function taking a launcher (ccy or cc) gives it.
const launcherParam = "launcher"

// TranscriptLauncher forbids naming a transcript directory for one launcher by a constant.
var TranscriptLauncher = &analysis.Analyzer{
	Name: "project_transcript_launcher",
	Doc: `project_transcript_launcher flags, outside internal/teamchat/transcript and test files, a call of
internal/teamchat/transcript's Dir whose launcher argument (the first) is a constant: a literal, a named
constant, or one in parentheses.

A ccy session keeps its transcripts in its checkout and a host cc session under Claude's own
home, so where a conversation's transcript is depends on the launcher that ran it. The seat
records' readers (SeatRan, TranscriptOf) named ccy's directory for every seat, so a host cc
seat's conversation was never found and its record could never restore (issue #448 defect 1,
Plan 00266 Task B.4).

It also flags, inside internal/conversation (the seat records' library, which serves both
launchers) outside test files, a constant given to a parameter named launcher: a launcher-neutral
function there that fixes one launcher answers for the other launcher's seats wrongly. ForSeats
looked up ccy's seats only and WaysOn named ccy's launch line, so "ccy-teams seats conversation"
could neither answer for nor name the repair of a cc seat (Plan 00266 review finding 5). A caller
outside the library that is itself one launcher's (the ccy launch's seat-resume) may name it.

Not caught: Dir handed on as a function value and called with a constant, a variable that only
ever holds one launcher, and a constant returned as a launcher rather than passed.

How to fix: pass the launcher the record names (a session record's Prefix, a seat record's
launcher), or the launcher the caller was given.`,
	Run:        perPass(runTranscriptLauncher),
	ResultType: noResultType,
}

func runTranscriptLauncher(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), transcriptPkg) || inTree(pass.Pkg.Path(), "qa") {
		return
	}
	library := ownedBy(pass.Pkg.Path(), conversationPkg)
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if len(call.Args) > 0 && isTranscriptDir(pass, call.Fun) && pass.TypesInfo.Types[call.Args[0]].Value != nil {
				pass.Reportf(call.Pos(), "a transcript directory named for one launcher: a ccy seat's and a cc seat's transcripts are in different places, so ask the record which launcher ran it (project_transcript_launcher)")
			}
			if library && constantLauncher(pass, call) {
				pass.Reportf(call.Pos(), "a launcher fixed by a constant in the seat records' library: a ccy seat and a cc seat are looked up and started differently, so take the launcher from the record or the caller (project_transcript_launcher)")
			}
			return true
		})
	}
}

// isTranscriptDir is whether fun names internal/teamchat/transcript's Dir.
func isTranscriptDir(pass *analysis.Pass, fun ast.Expr) bool {
	var id *ast.Ident
	switch e := ast.Unparen(fun).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return false
	}
	fn, ok := pass.TypesInfo.Uses[id].(*types.Func)
	return ok && fn.Name() == "Dir" && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), transcriptPkg)
}

// constantLauncher is whether call gives a constant to a parameter named launcher.
func constantLauncher(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn := calledFunc(pass, call)
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	for i := 0; i < sig.Params().Len() && i < len(call.Args); i++ {
		if sig.Params().At(i).Name() == launcherParam && pass.TypesInfo.Types[call.Args[i]].Value != nil {
			return true
		}
	}
	return false
}
