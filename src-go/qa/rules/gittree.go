package rules

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// qaGitTreePkg is the one package of the qa module that builds a git command: its Open asks git
// for the top level of the root a gate was given and refuses a root that is not it, and only the
// Tree it returns builds a command.
const qaGitTreePkg = "qa/internal/gittree"

// standingPkgs are the main module's packages whose question is about whatever work tree the shell
// stands in: the prompt is shown in any directory below a checkout, and the tree git finds from
// there is the answer, so no top level is meant.
var standingPkgs = []string{"internal/promptgit", "internal/promptfetch"}

// checkTopPkg.checkTopFunc is the main module's seam: it asks gitx's Git for the top level and
// refuses a directory that is not it. topLevelQuestion is the method it asks with, and topLevelFlag
// the word that asks the same of git itself.
const (
	checkTopPkg      = "internal/hostgit"
	checkTopFunc     = "CheckTop"
	topLevelQuestion = "TopLevel"
	topLevelFlag     = "--show-toplevel"
)

// checkoutParam is the name gitx gives the directory a method asks git about; a method without it
// (a clone's, a remote branch's tip) asks about no checkout.
const checkoutParam = "dir"

// qaProcPkg is the qa module's process runner.
const qaProcPkg = "qa/internal/proc"

// gitWrites are the git commands a test makes or changes a repository of its own with.
var gitWrites = []string{"add", "branch", "checkout", "clone", "commit", "config", "init", "merge", "push", "remote", "switch", "tag", "update-index", "update-ref", "worktree"}

// gitReads are the words that make one of gitWrites a question: config --get reads, config alone sets.
var gitReads = map[string][]string{
	"branch":   {"--list", "--show-current", "--contains"},
	"config":   {"--get", "--get-all", "--get-regexp", "--list", "-l"},
	"remote":   {"get-url", "show", "-v"},
	"tag":      {"--list", "-l", "--contains", "--points-at"},
	"worktree": {"list"},
}

// gitValueOptions are git's own options that take the next word as their value.
var gitValueOptions = []string{"-C", "-c", "--git-dir", "--work-tree"}

// qaModuleSegment is the path segment every package of the nested qa module carries. In the main
// module internal/gitx and project_git_unhardened own git.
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
js's runTool takes it).

Flagged in a test file of either module: a git question given word by word to the real runner
(proc.OS or execx.OS), such as a suite listing this repository's own files. A suite is a gate, and
in a copy inside another checkout it judges that checkout's list. A test of the main module is clean
when the same function also asks --show-toplevel.

Flagged in the main module, which asks git through gitx: each call of a method of gitx's Git, or of
an interface gitx's Git satisfies, that names a directory (TopLevel aside), when the package nowhere calls hostgit.CheckTop.
standingPkgs, the prompt's, are left out: the tree git finds from where the shell stands is their
question.

Not flagged: "git" compared with a program, or passed as any other argument; a slice whose first
word is not git; in a test, the argv a fake is expected to see, and a command that makes or changes
a repository (gitWrites), unless one of its words makes it a question (gitReads).

Not caught: a package that calls CheckTop after its other questions, or on another directory; a test
of the main module that asks --show-toplevel and does not compare it; a test's git behind a helper that takes the words, or in a command held in a
variable; an argv built element by element or its program taken from a variable that is not a
constant; git run under another name (a path to it, a shell).

How to fix: open the root with gittree.Open, which exits the gate as unable to judge (naming the
root and the top level git found) when they differ, and build each command with the Tree's Cmd.
A suite does the same: gittree.Open over proc.OS, then the Tree's Cmd. In the main module call
hostgit.CheckTop on the directory before any other question.`,
	Run:        perPass(runQAGitTree),
	ResultType: noResultType,
}

func runQAGitTree(pass *analysis.Pass) {
	path := basePkgPath(pass.Pkg.Path())
	inQA := ownedByTree(path, qaModuleSegment)
	if ownedBy(path, qaGitTreePkg) {
		return
	}
	judgeSuites(pass, inQA)
	if !inQA {
		if !ownedByAny(path, standingPkgs) && !ownedBy(path, gitxPkg) {
			judgeGitxQuestions(pass)
		}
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

// judgeSuites reports each git question a test file puts to the real runner word by word.
func judgeSuites(pass *analysis.Pass, inQA bool) {
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if inQA || !mentionsConst(pass, decl, topLevelFlag) {
				judgeSuiteDecl(pass, decl)
			}
		}
	}
}

func judgeSuiteDecl(pass *analysis.Pass, decl ast.Decl) {
	for n := range ast.Preorder(decl) {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isRealRun(calledFunc(pass, call)) {
			continue
		}
		if at := realGitQuestion(pass, call); at != nil {
			pass.Reportf(at.Pos(), "a suite asks git about a directory nobody checked: in a copy inside another checkout git answers for that checkout; open the root with gittree.Open, or in the main module compare --show-toplevel with it first")
		}
	}
}

// isRealRun is whether fn is the Run of proc's or execx's OS, which starts the program.
func isRealRun(fn *types.Func) bool {
	if fn == nil || fn.Name() != "Run" || fn.Pkg() == nil {
		return false
	}
	return recvNamed(fn) == "OS" && (ownedBy(fn.Pkg().Path(), qaProcPkg) || ownedBy(fn.Pkg().Path(), execxPkg))
}

// recvNamed is the name of the type fn is a method of, or "".
func recvNamed(fn *types.Func) string {
	recv := fn.Signature().Recv()
	if recv == nil {
		return ""
	}
	t := recv.Type()
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}

// realGitQuestion is the command literal among the call's arguments when its words are git and a
// command that is no write: Argv with git first, or Name git beside Args.
func realGitQuestion(pass *analysis.Pass, call *ast.CallExpr) ast.Expr {
	for _, arg := range call.Args {
		lit, ok := arg.(*ast.CompositeLit)
		if !ok {
			continue
		}
		words := commandWords(pass, lit)
		if len(words) == 0 || words[0] != gitProgramName {
			continue
		}
		if verb := gitWord(words[1:]); verb != "" && (!slices.Contains(gitWrites, verb) || readsWith(verb, words)) {
			return lit
		}
	}
	return nil
}

// readsWith is whether one of words makes the writing command verb a question.
func readsWith(verb string, words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(gitReads[verb], w) })
}

// commandWords is the words of a command literal, "" for one that is no constant.
func commandWords(pass *analysis.Pass, cmd *ast.CompositeLit) []string {
	var words []string
	for _, elt := range cmd.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "Name":
			words = append([]string{constOrEmpty(pass, kv.Value)}, words...)
		case "Argv", "Args":
			list, ok := kv.Value.(*ast.CompositeLit)
			if !ok {
				continue
			}
			for _, w := range list.Elts {
				words = append(words, constOrEmpty(pass, w))
			}
		}
	}
	return words
}

func constOrEmpty(pass *analysis.Pass, expr ast.Expr) string {
	if s, ok := stringConst(pass, expr); ok {
		return s
	}
	return ""
}

// gitWord is the git command in the words after the program, past git's own options, or "".
func gitWord(words []string) string {
	for i := 0; i < len(words); i++ {
		if slices.Contains(gitValueOptions, words[i]) {
			i++
			continue
		}
		if !strings.HasPrefix(words[i], "-") {
			return words[i]
		}
	}
	return ""
}

// mentionsConst is whether node holds the constant string want.
func mentionsConst(pass *analysis.Pass, node ast.Node, want string) bool {
	for n := range ast.Preorder(node) {
		if expr, ok := n.(ast.Expr); ok && constOrEmpty(pass, expr) == want {
			return true
		}
	}
	return false
}

// judgeGitxQuestions reports every question a package of the main module puts to gitx's Git about a
// directory when it never checks that the directory is a top level.
func judgeGitxQuestions(pass *analysis.Pass) {
	git := gitxGit(pass)
	if git == nil {
		return
	}
	var asked []*ast.CallExpr
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for n := range ast.Preorder(f) {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				continue
			}
			fn := calledFunc(pass, call)
			if isCheckTop(fn) {
				return
			}
			if isGitxMethod(fn, git) && fn.Name() != topLevelQuestion && asksOfCheckout(fn) {
				asked = append(asked, call)
			}
		}
	}
	for _, call := range asked {
		pass.Reportf(call.Pos(), "git is asked about a checkout and the package never calls hostgit.CheckTop: git answers for the work tree it finds from the directory, which may be another checkout around it; check the directory first")
	}
}

// isCheckTop is whether fn is the main module's seam.
func isCheckTop(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && fn.Name() == checkTopFunc && ownedBy(fn.Pkg().Path(), checkTopPkg)
}

// gitxGit is gitx's Git as the package imports it, or nil.
func gitxGit(pass *analysis.Pass) *types.Pointer {
	for _, imp := range pass.Pkg.Imports() {
		if !ownedBy(imp.Path(), gitxPkg) {
			continue
		}
		if obj, ok := imp.Scope().Lookup("Git").(*types.TypeName); ok {
			return types.NewPointer(obj.Type())
		}
	}
	return nil
}

// isGitxMethod is whether fn is a method of gitx's Git, or of an interface it satisfies.
func isGitxMethod(fn *types.Func, git *types.Pointer) bool {
	if fn == nil || fn.Signature().Recv() == nil {
		return false
	}
	if iface, ok := fn.Signature().Recv().Type().Underlying().(*types.Interface); ok {
		return types.Implements(git, iface)
	}
	return fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), gitxPkg) && recvNamed(fn) == "Git"
}

// asksOfCheckout is whether fn takes the directory git is asked in.
func asksOfCheckout(fn *types.Func) bool {
	for v := range fn.Signature().Params().Variables() {
		if v.Name() == checkoutParam {
			return true
		}
	}
	return false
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
