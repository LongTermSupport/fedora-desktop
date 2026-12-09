package rules

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// GroupKillSeam confines process-group and session control to the runner.
var GroupKillSeam = &analysis.Analyzer{
	Name: "project_group_kill_seam",
	Doc: `project_group_kill_seam forbids process-group and session control outside the runner.

Flagged outside qa/internal/proc and internal/execx: a call of syscall.Kill (or unix.Kill) whose
pid is negated, which signals a whole process group; SysProcAttr's Setpgid, Setsid, Pgid, Setctty
and Foreground fields, set in a literal or by assignment; and calls of syscall.Setpgid,
syscall.Setsid and their unix twins.

A timeout that kills one group reaches only that group. A command the first command started in a
group or session of its own is not in it, and a SIGKILLed command cannot pass the kill on, so it
outlives the timeout: qa-changed's 30-minute timeout left go-qa running because qa-lock started it
through the same runner, in a group of its own (issue 610). The runner's one reaper
(qa/internal/proc) therefore ends the whole tree, found through /proc, and every group or session
is made there; a second place that makes or kills groups is a second way to leave a command
behind.

Not caught: a negative pid built in a variable (the call's argument is judged, not its value),
and a process started outside the runner (project_seam_exec's business).

How to fix: run the command through the runner; add the capability to qa/internal/proc if it
is missing.`,
	Run:        perPass(runGroupKillSeam),
	ResultType: noResultType,
}

// groupFields are the SysProcAttr fields that put a child in a group or session of its own, or
// give it a terminal's foreground group.
var groupFields = []string{"Setpgid", "Setsid", "Pgid", "Setctty", "Foreground"}

// groupFuncs are the functions that make a group or session, by package path and name.
var groupFuncs = map[string][]string{
	syscallPkg:              {"Setpgid", "Setsid"},
	"golang.org/x/sys/unix": {"Setpgid", "Setsid"},
}

func runGroupKillSeam(pass *analysis.Pass) {
	if ownedByAny(pass.Pkg.Path(), execOwners) {
		return
	}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				checkGroupKill(pass, n)
			case *ast.Ident:
				checkGroupUse(pass, n)
			}
			return true
		})
	}
}

// checkGroupKill reports a Kill whose pid argument is negated.
func checkGroupKill(pass *analysis.Pass, call *ast.CallExpr) {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() == nil || fn.Name() != "Kill" || !isSignalPkg(fn.Pkg().Path()) || len(call.Args) == 0 {
		return
	}
	if neg, ok := ast.Unparen(call.Args[0]).(*ast.UnaryExpr); ok && neg.Op.String() == "-" {
		pass.Reportf(call.Pos(), "%s.Kill of a process group outside %s: a command in a group or session of its own outlives it; run the command through the runner, which ends the whole tree", fn.Pkg().Name(), "qa/internal/proc")
	}
}

// checkGroupUse reports a group-making SysProcAttr field or function named outside the runner.
func checkGroupUse(pass *analysis.Pass, id *ast.Ident) {
	switch obj := pass.TypesInfo.Uses[id].(type) {
	case *types.Var:
		if obj.IsField() && obj.Pkg() != nil && obj.Pkg().Path() == syscallPkg && slices.Contains(groupFields, obj.Name()) {
			pass.Reportf(id.Pos(), "SysProcAttr.%s outside qa/internal/proc: the runner makes every group and ends the whole tree on a timeout; run the command through it", obj.Name())
		}
	case *types.Func:
		if obj.Pkg() != nil && slices.Contains(groupFuncs[obj.Pkg().Path()], obj.Name()) && receiverNamed(obj) == nil {
			pass.Reportf(id.Pos(), "%s.%s outside qa/internal/proc: the runner makes every group and ends the whole tree on a timeout; run the command through it", obj.Pkg().Name(), obj.Name())
		}
	}
}

// isSignalPkg is whether path is a package whose Kill signals a pid.
func isSignalPkg(path string) bool {
	return path == syscallPkg || strings.HasSuffix(path, "golang.org/x/sys/unix")
}
