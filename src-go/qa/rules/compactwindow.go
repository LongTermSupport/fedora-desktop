package rules

import (
	"go/ast"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// compactWindowVar is the variable the rule confines.
const compactWindowVar = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"

// compactWindowOwners are the packages that name it: the one that decides it, and this rule.
var compactWindowOwners = []string{"internal/compactwindow", rulesPkg}

// CompactWindowFixed confines the auto-compact window variable to package compactwindow.
var CompactWindowFixed = &analysis.Analyzer{
	Name: "project_compact_window_fixed",
	Doc: `project_compact_window_fixed flags every constant string expression, outside package
internal/compactwindow, this rule's own package and test files, whose value names CLAUDE_CODE_AUTO_COMPACT_WINDOW:
the name alone, or an environment entry starting with it ("CLAUDE_CODE_AUTO_COMPACT_WINDOW=...").
An expression is judged whole, so a name spelt in pieces, or an entry built from the package's own
Var and Default constants, is the name; a use of compactwindow.Var alone is an identifier, not an
expression of its own text, and is not reported.

The variable beats a project's autoCompactWindow setting, so a launcher that sets it from a
constant overrides every project's own window (lts-agentic-ccy issue 119: ccy, cc-claude and ccc
each set 600000 unconditionally). Package compactwindow decides whether to export it (W1-W5 in its
package doc): the owner's export first, then the project's setting, then the default.

Not caught: a name built at run time (fmt.Sprintf, a byte slice), or read from a file. The bash
launchers are held by the semgrep rule ccy-compact-window-fixed (CLAUDE/QA.md).

How to fix: ask compactwindow.Decide and pass Window.Export (nothing when it is empty), with
compactwindow.Entry for the environment entry.`,
	Run:        perPass(runCompactWindowFixed),
	ResultType: noResultType,
}

func runCompactWindowFixed(pass *analysis.Pass) {
	if ownedByAny(pass.Pkg.Path(), compactWindowOwners) {
		return
	}
	for _, f := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(f.Pos()).Filename, "_test.go") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			if _, ident := e.(*ast.Ident); ident {
				return true
			}
			if _, sel := e.(*ast.SelectorExpr); sel {
				return true
			}
			s, ok := constString(pass, e)
			if !ok || (s != compactWindowVar && !strings.HasPrefix(s, compactWindowVar+"=")) {
				return true
			}
			pass.Reportf(e.Pos(), "the auto-compact window variable named outside package compactwindow (project_compact_window_fixed): it beats the project's autoCompactWindow, so ask compactwindow.Decide and export only Window.Export")
			return false
		})
	}
}
