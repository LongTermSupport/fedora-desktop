package rules

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

const desktopLaunchEnvFix = " (project_desktop_launch_caller_env): it is started for the person at the desktop, so it gets the desktop session's environment and nothing of the caller's; a deploy or an agent that starts it hands it the agent's token and leaves out the session's input method and session variables. Set CleanEnv: true and Env to desktopenv.Read's answer (the user manager's environment)"

// DesktopLaunchEnv flags an execx.Cmd that starts a desktop application without CleanEnv.
var DesktopLaunchEnv = &analysis.Analyzer{
	Name: "project_desktop_launch_caller_env",
	Doc: `project_desktop_launch_caller_env flags an internal/execx Cmd literal that starts a desktop
application (gio launch or gio open, xdg-open, gtk-launch, flatpak run, anywhere in its words, so
systemd-run --user --scope -- gio launch counts) whose CleanEnv is not the constant true, in the
literal or by an assignment to the variable the literal is assigned to, in the same function.

A desktop application is started for the person at the desktop. Started from a process, it
inherits that process's environment, and a user scope (systemd-run --scope) is forked by
systemd-run itself, so it does too. The defect it exists for: Plan 00276's deploy reopened
Lightning from the meta-deploy shell, an agent's, and the instance carried the agent's
CLAUDE_CODE_MESSAGING_TOKEN, CLAUDE_CODE_SESSION_ID and exported BASH_FUNC_* helpers, and lacked
the session's QT_IM_MODULE, XMODIFIERS and XDG_SESSION_* (issue #587). The sweep found
ccy-teams' client launch and open's gio launch.

Only literals are judged; the words are the constant Name and the constant elements of an Args
slice literal. Not caught: an application named or argued at run time, a Cmd built field by
field without a literal, CleanEnv set in another function. Test files are not judged.

How to fix: Env from desktopenv.Read (the environment the user's systemd manager starts a unit
with, which the desktop session imports its variables into) and CleanEnv: true.`,
	Run:        perPass(runDesktopLaunchEnv),
	ResultType: noResultType,
}

func runDesktopLaunchEnv(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				judgeDesktopLaunchEnv(pass, fd.Body)
			}
		}
	}
}

// judgeDesktopLaunchEnv reports each desktop launch literal in body that is not given CleanEnv true.
func judgeDesktopLaunchEnv(pass *analysis.Pass, body *ast.BlockStmt) {
	litVar := map[*ast.CompositeLit]types.Object{}
	cleaned := map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, lhs := range as.Lhs {
			recordCleanEnvAssign(pass, lhs, as.Rhs[i], litVar, cleaned)
		}
		return true
	})
	ast.Inspect(body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok {
			judgeDesktopLaunchLit(pass, lit, cleaned[litVar[lit]])
		}
		return true
	})
}

// judgeDesktopLaunchLit reports lit when it is an execx.Cmd that starts a desktop application
// and neither sets CleanEnv to the constant true nor is cleaned by a later assignment.
func judgeDesktopLaunchLit(pass *analysis.Pass, lit *ast.CompositeLit, cleanedLater bool) {
	if !isExecxCmd(pass.TypesInfo.TypeOf(lit)) {
		return
	}
	fields := map[string]ast.Expr{}
	for _, elt := range lit.Elts {
		if kv, isKV := elt.(*ast.KeyValueExpr); isKV {
			if key, isIdent := kv.Key.(*ast.Ident); isIdent {
				fields[key.Name] = kv.Value
			}
		}
	}
	if !startsDesktopApp(launcherWords(pass, fields)) {
		return
	}
	if isConstTrue(pass, fields["CleanEnv"]) || cleanedLater {
		return
	}
	pass.Reportf(lit.Pos(), "desktop application launched with the caller's environment%s", desktopLaunchEnvFix)
}

// recordCleanEnvAssign notes a Cmd literal assigned to a variable, and the constant true
// assigned to a variable's CleanEnv.
func recordCleanEnvAssign(pass *analysis.Pass, lhs, rhs ast.Expr, litVar map[*ast.CompositeLit]types.Object, cleaned map[types.Object]bool) {
	if id, isIdent := lhs.(*ast.Ident); isIdent {
		if lit, isLit := ast.Unparen(rhs).(*ast.CompositeLit); isLit {
			if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
				litVar[lit] = obj
			}
		}
		return
	}
	sel, isSel := lhs.(*ast.SelectorExpr)
	if !isSel || sel.Sel.Name != "CleanEnv" || !isConstTrue(pass, rhs) {
		return
	}
	if id, isIdent := sel.X.(*ast.Ident); isIdent {
		if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
			cleaned[obj] = true
		}
	}
}

// isConstTrue is whether e is present and the boolean constant true.
func isConstTrue(pass *analysis.Pass, e ast.Expr) bool {
	if e == nil {
		return false
	}
	tv, ok := pass.TypesInfo.Types[e]
	return ok && tv.Value != nil && tv.Value.Kind() == constant.Bool && constant.BoolVal(tv.Value)
}

// startsDesktopApp is whether words start a desktop application: gio launch or open, xdg-open,
// gtk-launch, flatpak run.
func startsDesktopApp(words []string) bool {
	for i, w := range words {
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch {
		case w == "xdg-open", w == "gtk-launch":
			return true
		case w == "gio" && (next == "launch" || next == "open"):
			return true
		case w == "flatpak" && next == "run":
			return true
		}
	}
	return false
}
