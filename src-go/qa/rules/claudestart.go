package rules

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// claudeCheck is the checkoutpin function that must pass before claude starts on the host.
const claudeCheck = "CheckClaudeConfig"

const claudeStartFix = " (project_claude_start_unpinned): host claude loads the checkout's hook settings, MCP list and CLAUDE.md files, which a ccy container mounting it can write, so call checkoutpin.CheckClaudeConfig first in the same function and start claude only when it returns nil"

// ClaudeStartUnpinned holds that claude starts on the host only behind the approval check.
var ClaudeStartUnpinned = &analysis.Analyzer{
	Name: "project_claude_start_unpinned",
	Doc: `project_claude_start_unpinned flags, in src-go's internal/ and cmd/ trees, every composite
literal of internal/execx's Cmd whose Name is the constant "claude" (spelt out, or a constant of
that value) with no call of internal/checkoutpin's CheckClaudeConfig before it in the same
function (a closure is a function of its own).

Host claude loads the checkout's .claude/settings.json and .claude/settings.local.json (whose
hooks it runs on the host), .mcp.json (whose servers it starts) and its CLAUDE.md files, and any
checkout may be mounted read-write into a ccy container. Started unchecked, a container's write
to those files is code the host runs at the next cc launch or restore (Plan 00266 Task A.7, issue
#445, class "host launcher applies container-writable checkout config"). The defect the rule
exists for was cc-claude's exec of claude.

Test files are not judged: they build the command they expect a fake to see. The nested qa
module is not judged.

Not caught: claude started under another name (a path to it, a shell, a wrapper's argv such as
teamchat run's "-- claude", which reaches claude through cc-claude), a check whose answer is
ignored, and a check made in another function before this one is called.

How to fix: err := checkoutpin.CheckClaudeConfig(getenv, dir, stderr), and exec claude only when
err is nil.`,
	Run:        perPass(runClaudeStartUnpinned),
	ResultType: noResultType,
}

func runClaudeStartUnpinned(pass *analysis.Pass) {
	path := pass.Pkg.Path()
	judged := inTree(path, "internal") || inTree(path, "cmd")
	if !judged || inTree(path, "qa") {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				judgeClaudeStarts(pass, fd.Body)
			}
		}
	}
}

// judgeClaudeStarts reports each claude Cmd in body (a closure judged on its own) with no
// approval check called before it in the same body.
func judgeClaudeStarts(pass *analysis.Pass, body *ast.BlockStmt) {
	checked := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			judgeClaudeStarts(pass, n.Body)
			return false
		case *ast.CallExpr:
			if isClaudeCheck(pass, n) {
				checked = true
			}
		case *ast.CompositeLit:
			if !checked && isClaudeCmd(pass, n) {
				pass.Reportf(n.Pos(), "claude started on the host with no approval check%s", claudeStartFix)
			}
		}
		return true
	})
}

// isClaudeCheck is whether call is checkoutpin's CheckClaudeConfig.
func isClaudeCheck(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	return ok && fn.Name() == claudeCheck && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), checkoutPinPkg)
}

// isClaudeCmd is whether lit is an execx.Cmd whose Name is the constant "claude".
func isClaudeCmd(pass *analysis.Pass, lit *ast.CompositeLit) bool {
	if !isExecxCmd(pass.TypesInfo.TypeOf(lit)) {
		return false
	}
	for _, elt := range lit.Elts {
		kv, isKV := elt.(*ast.KeyValueExpr)
		if !isKV {
			continue
		}
		key, isIdent := kv.Key.(*ast.Ident)
		if !isIdent || key.Name != "Name" {
			continue
		}
		tv, found := pass.TypesInfo.Types[kv.Value]
		if found && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == "claude" {
			return true
		}
	}
	return false
}
