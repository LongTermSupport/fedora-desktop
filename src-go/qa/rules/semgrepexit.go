package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// procPkg owns the runner's Result, whose Code field is a command's exit status.
const procPkg = "qa/internal/proc"

const semgrepExitMessage = "semgrep's exit status judged outside semgrepreport in a function that runs semgrep in JSON mode (project_semgrep_exit_judged): on an abnormal exit the cause is in the report's errors, not on stderr; judge the run with semgrepreport.ExitError"

// SemgrepExitJudged holds the judgement of a JSON-mode semgrep run's exit status to semgrepreport.
var SemgrepExitJudged = &analysis.Analyzer{
	Name: "project_semgrep_exit_judged",
	Doc: `project_semgrep_exit_judged flags, outside package semgrepreport and outside test files, a
function that runs semgrep in JSON mode (it holds the string constant "semgrep" and a constant
"--json", "--json-output" or "--json-output=<file>") and judges the exit status of a run itself:
a comparison (==, !=, <, <=, >, >=) with the Code field of the runner's proc.Result, a switch on
that field, or a copy of it into a variable (an assignment or a definition, which only defers
the comparison).

In JSON mode semgrep writes the cause of an abnormal exit (2 or more: a rule it cannot load, a
target it cannot read, an internal fault) into the report's errors array, on stdout or in the
--json-output file, and with --quiet stderr is usually empty. A gate that judges the exit
status itself prints "semgrep failed (exit 2)" and whatever stderr held, and the cause is lost
(issue #706: qa-changed's argv-leak gate failed once with that bare line and passed on a rerun,
with nothing to diagnose).

Handing the status on as a value (a call's argument, a field of a composite literal) is not
flagged: semgrepreport.ExitError takes it that way, and a check result carries it.

Not caught: a run whose argv is built in one function and whose Result is judged in another
(neither holds both the program name and the comparison), a program name or flag computed at
run time, a status read through another type than proc.Result, and a semgrep run by a program in
another language (none exists: every scripts/qa-*.bash naming semgrep runs a Go tool).

How to fix: pass the status, the report (stdout, or the --json-output file's contents) and
stderr to semgrepreport.ExitError, which is nil for 0 and 1 and otherwise names the status, each
error the report holds (or the report as written when it is not one) and stderr.`,
	Run:        perPass(runSemgrepExitJudged),
	ResultType: noResultType,
}

func runSemgrepExitJudged(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), semgrepReportPkg) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil && runsSemgrepJSON(pass, fd.Body) {
				for _, n := range exitJudgements(pass, fd.Body) {
					pass.Reportf(n.Pos(), semgrepExitMessage)
				}
			}
		}
	}
}

// runsSemgrepJSON is whether body names semgrep and one of its JSON output flags.
func runsSemgrepJSON(pass *analysis.Pass, body *ast.BlockStmt) bool {
	names, json := false, false
	ast.Inspect(body, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		switch text := constText(pass, e); {
		case text == "semgrep":
			names = true
		case text == "--json", text == "--json-output", strings.HasPrefix(text, "--json-output="):
			json = true
		}
		return true
	})
	return names && json
}

// exitJudgements is every place in body that judges a proc.Result's Code itself.
func exitJudgements(pass *analysis.Pass, body *ast.BlockStmt) []ast.Node {
	var found []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		for _, e := range judgedOperands(n) {
			if isExitCode(pass, e) {
				found = append(found, n)
				break
			}
		}
		return true
	})
	return found
}

// judgedOperands is what n judges or copies: a comparison's operands, a switch's tag, an
// assignment's or a declaration's values.
func judgedOperands(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		if isComparison(n.Op) {
			return []ast.Expr{n.X, n.Y}
		}
	case *ast.SwitchStmt:
		if n.Tag != nil {
			return []ast.Expr{n.Tag}
		}
	case *ast.AssignStmt:
		return n.Rhs
	case *ast.ValueSpec:
		return n.Values
	}
	return nil
}

// comparisons are the operators that compare two values.
var comparisons = []token.Token{token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ}

// isComparison is whether op compares two values.
func isComparison(op token.Token) bool { return slices.Contains(comparisons, op) }

// isExitCode is whether e selects the Code field of the runner's proc.Result.
func isExitCode(pass *analysis.Pass, e ast.Expr) bool {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Code" {
		return false
	}
	selection := pass.TypesInfo.Selections[sel]
	if selection == nil || selection.Kind() != types.FieldVal {
		return false
	}
	recv := selection.Recv()
	if p, isPtr := recv.(*types.Pointer); isPtr {
		recv = p.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Name() != "Result" || named.Obj().Pkg() == nil {
		return false
	}
	return ownedBy(named.Obj().Pkg().Path(), procPkg)
}
