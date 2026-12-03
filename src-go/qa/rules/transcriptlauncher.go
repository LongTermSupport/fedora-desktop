package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// transcriptPkg owns the transcript directories: its Dir is the table of where each launcher
// (ccy, cc) keeps a session's transcripts.
const transcriptPkg = "internal/transcript"

// TranscriptLauncher forbids naming a transcript directory for one launcher by a constant.
var TranscriptLauncher = &analysis.Analyzer{
	Name: "project_transcript_launcher",
	Doc: `project_transcript_launcher flags, outside internal/transcript and test files, a call of
internal/transcript's Dir whose launcher argument (the first) is a constant: a literal, a named
constant, or one in parentheses.

A ccy session keeps its transcripts in its checkout and a host cc session under Claude's own
home, so where a conversation's transcript is depends on the launcher that ran it. The seat
records' readers (SeatRan, TranscriptOf) named ccy's directory for every seat, so a host cc
seat's conversation was never found and its record could never restore (issue #448 defect 1,
Plan 00266 Task B.4).

Not caught: Dir handed on as a function value and called with a constant, and a variable that
only ever holds one launcher.

How to fix: pass the launcher the record names (a session record's Prefix, a seat record's
launcher), or the launcher the caller was given.`,
	Run:        perPass(runTranscriptLauncher),
	ResultType: noResultType,
}

func runTranscriptLauncher(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), transcriptPkg) || inTree(pass.Pkg.Path(), "qa") {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if ok && len(call.Args) > 0 && isTranscriptDir(pass, call.Fun) && pass.TypesInfo.Types[call.Args[0]].Value != nil {
				pass.Reportf(call.Pos(), "a transcript directory named for one launcher: a ccy seat's and a cc seat's transcripts are in different places, so ask the record which launcher ran it (project_transcript_launcher)")
			}
			return true
		})
	}
}

// isTranscriptDir is whether fun names internal/transcript's Dir.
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
