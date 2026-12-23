package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// qaGitTreePkg is the one package of the qa module that builds a git command: its Open asks git
// for the top level of the root a gate was given and refuses a root that is not it, and only the
// Tree it returns builds a command.
const qaGitTreePkg = "qa/internal/gittree"

// qaModuleSegment is the path segment every package of the nested qa module carries; the main
// module has none, and there internal/gitx and project_git_unhardened own git.
const qaModuleSegment = "qa"

// gitProgramName is the program a QA gate asks about its tree.
const gitProgramName = "git"

// QAGitTree confines the building of a git command in the qa module to qa/internal/gittree.
var QAGitTree = &analysis.Analyzer{
	Name: "project_qa_git_tree",
	Doc: `git command built outside qa/internal/gittree in the qa module (Defence Before Fix, issue #752).

A QA gate asks git about the root it was given: what git would publish, HEAD, a base, the common
directory, the hooks path. git answers for the work tree it finds from that directory, which is
the root's own only when the root is that work tree's top level. Run in a copy of a commit placed
inside another checkout, qa-bash-limits named the enclosing checkout's HEAD as having no allowlist
and qa-ansible found no playbook, because git answered for the enclosing checkout; the same gate
could as well pass over files it never read. A root below a work tree's top is judged by the whole
tree's listing.

Flagged in a package of the qa module outside qa/internal/gittree, test files aside: a constant
"git" (a literal or a named constant) as the first element of a string slice literal, the argv of
a command or the head of one built by append; and a constant "git" handed as the program to a
function that takes its arguments after it (a string parameter followed by ...string, as
exec.Command does), or as the first word of a ...string argv tail given word by word (as
ghscopes' runTool takes it).

Not flagged: "git" compared with a program, or passed as any other argument; a slice whose first
word is not git. Test files are not judged: they build the argv they expect a fake to see.

Not caught: an argv built element by element or its program taken from a variable that is not a
constant; git run under another name (a path to it, a shell).

How to fix: open the root with gittree.Open, which exits the gate as unable to judge (naming the
root and the top level git found) when they differ, and build each command with the Tree's Cmd.`,
	Run:        perPass(runQAGitTree),
	ResultType: noResultType,
}

func runQAGitTree(pass *analysis.Pass) {
	path := basePkgPath(pass.Pkg.Path())
	if !ownedByTree(path, qaModuleSegment) || ownedBy(path, qaGitTreePkg) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				judgeGitArgv(pass, n)
			case *ast.CallExpr:
				judgeGitProgramArg(pass, n)
			}
			return true
		})
	}
}

// judgeGitArgv reports a string slice literal whose first element is the constant git.
func judgeGitArgv(pass *analysis.Pass, lit *ast.CompositeLit) {
	if len(lit.Elts) == 0 || !isStringSliceType(pass.TypesInfo.TypeOf(lit)) {
		return
	}
	if isGitConst(pass, lit.Elts[0]) {
		reportQAGit(pass, lit.Elts[0])
	}
}

// judgeGitProgramArg reports the constant git handed to a string parameter that a ...string
// parameter follows: the program of a runner that takes its arguments after it.
func judgeGitProgramArg(pass *analysis.Pass, call *ast.CallExpr) {
	sig, ok := pass.TypesInfo.TypeOf(call.Fun).(*types.Signature)
	if !ok || !sig.Variadic() {
		return
	}
	params := sig.Params()
	if !isStringSliceType(params.At(params.Len() - 1).Type()) {
		return
	}
	if head := params.Len() - 1; !call.Ellipsis.IsValid() && head < len(call.Args) && isGitConst(pass, call.Args[head]) {
		reportQAGit(pass, call.Args[head])
		return
	}
	program := params.Len() - 2
	if program < 0 || program >= len(call.Args) || !isStringType(params.At(program).Type()) {
		return
	}
	if isGitConst(pass, call.Args[program]) {
		reportQAGit(pass, call.Args[program])
	}
}

func reportQAGit(pass *analysis.Pass, at ast.Expr) {
	pass.Reportf(at.Pos(), "git command built outside %s: git answers for the work tree it finds from the directory, which is the root's only when the root is its top level; open the root with gittree.Open and build the command with the Tree's Cmd", qaGitTreePkg)
}

// isGitConst is whether expr is a constant string equal to git.
func isGitConst(pass *analysis.Pass, expr ast.Expr) bool {
	s, ok := stringConst(pass, expr)
	return ok && s == gitProgramName
}

// isStringSliceType is whether t is a slice of strings.
func isStringSliceType(t types.Type) bool {
	if t == nil {
		return false
	}
	s, ok := t.Underlying().(*types.Slice)
	return ok && isStringType(s.Elem())
}

// isStringType is whether t is a string.
func isStringType(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}
