package rules

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// gitxPkg owns every git src-go starts (commandOwners), and its command function is the one
// builder of a git command (Plan 00266 Phase A, "Git in a mounted checkout").
const gitxPkg = "internal/gitx"

// gitSeam is the function of gitxPkg that builds a git command under the hardening.
const gitSeam = "command"

const gitHardenFix = " (project_git_unhardened): a checkout a container mounts holds a .git/config the container can write, and a git built here reads it unhardened (its fsmonitor, hooks and ssh command run on the host); build it with gitx's command, under the hardening, and probe first with checkedRun for a verb that can start a filter, driver or helper"

// GitHarden confines the building of a git command to gitx's command.
var GitHarden = &analysis.Analyzer{
	Name: "project_git_unhardened",
	Doc: `project_git_unhardened flags every composite literal of internal/execx's Cmd whose Name is
the constant "git" (spelled out, or a constant of that value), except in the function command of
internal/gitx.

A checkout a ccy container mounts is the container's to write, .git/config and .git/hooks
included, and gitx runs git on the host in such checkouts: cc-project-dir, the teams flows, the
launcher's in-repo check, the shell prompt's fetch and run.bash's checkout gate. Git reads the
repository's own config, so a planted core.fsmonitor, core.hooksPath or core.sshCommand was a
program the host ran (Plan 00266 Phase A, class "host git runs a mounted checkout's own config").
gitx's command gives every git command-scope configuration (GIT_CONFIG_*) that outranks the
repository's value of each such key; its checkedRun first refuses a repository whose own config
names a filter, a diff or merge driver, a credential helper or another remote's upload-pack,
which no override can reach. The defect the rule exists for was gitx's own two builders (run and
ProjectHere); the sweep found the prompt fetch and the checkout gate's fetch.

Test files are not judged: they build the command they expect a fake to see.

Not caught: a Cmd whose Name is set after it is built, or a git run under another name (a
path to it, a shell).

How to fix: command(dir, ssh, args...), run through g.runCmd, or g.run / g.checkedRun.`,
	Run:        perPass(runGitHarden),
	ResultType: noResultType,
}

func runGitHarden(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if ownedBy(pass.Pkg.Path(), gitxPkg) && funcName(decl) == gitSeam {
				continue
			}
			judgeGitCommands(pass, decl)
		}
	}
}

// judgeGitCommands reports each execx.Cmd literal in decl whose Name is "git".
func judgeGitCommands(pass *analysis.Pass, decl ast.Decl) {
	ast.Inspect(decl, func(n ast.Node) bool {
		lit, isLit := n.(*ast.CompositeLit)
		if !isLit || !isExecxCmd(pass.TypesInfo.TypeOf(lit)) {
			return true
		}
		for _, elt := range lit.Elts {
			kv, isKV := elt.(*ast.KeyValueExpr)
			if !isKV {
				continue
			}
			if key, isIdent := kv.Key.(*ast.Ident); isIdent && key.Name == "Name" && isGitName(pass, kv.Value) {
				pass.Reportf(lit.Pos(), "git command built outside gitx.command%s", gitHardenFix)
			}
		}
		return true
	})
}

// isExecxCmd is whether t is internal/execx's Cmd.
func isExecxCmd(t types.Type) bool {
	named, isNamedType := t.(*types.Named)
	if !isNamedType || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "Cmd" && ownedBy(named.Obj().Pkg().Path(), execxPkg)
}

// isGitName is whether e is a constant whose value is "git".
func isGitName(pass *analysis.Pass, e ast.Expr) bool {
	tv, found := pass.TypesInfo.Types[e]
	return found && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == "git"
}
