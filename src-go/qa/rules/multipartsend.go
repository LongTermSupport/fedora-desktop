package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// MultipartSendUnchecked forbids a teamchat send of several parts in which a limit can refuse a
// later part after earlier ones were posted: every send made in a loop must follow a whole check
// of the parts, (*Engine).admitsAll, which runs every part's admission before the first is sent.
var MultipartSendUnchecked = &analysis.Analyzer{
	Name: "project_multipart_send_unchecked",
	Doc: `project_multipart_send_unchecked flags, in the non-test files of teamchat's engine
package (internal/teamchat/member/engine), a send made inside a for or range loop, when the
function the loop is in makes no whole check before the loop: a call of (*Engine).admitsAll, or
of a function of the package that calls it itself (digestFits). A send is a call of
(*Engine).send or of a function of the package that calls it itself (a one-part wrapper); a call
inside a function literal in the loop counts as in the loop.

Each send spends the sender's budgets in its own Admit: the hour's report window, the duplicate
window and the send bucket (A 11.1, 11.2). A verb that sends its parts one after another and
checks only some of those budgets first can post part 1 and have part 2 refused, leaving half a
message in the room for a reason it could have seen coming. questions --digest checked the report
window alone, so the send bucket (send_burst as low as 1) and the duplicate window could cut a
digest in half (Plan 00271 review, finding 1).

admitsAll runs each part's Admit in order over a copy of the store, the same check each send
makes, so a part any limit would refuse refuses the whole before anything is spent or posted.

It also flags, in a function that makes that whole check, a send or questions post (a call of
(*Engine).send or (*Engine).qpost, or of a one-level wrapper of either) made before the first
check: it spends the budget the check then judges the parts against, so the check's refusal
says nothing was posted when something was (questions --digest posted its thread openers before
its check, issue #506 review).

Not flagged: a send in no loop; a loop the check precedes in its function; a call two levels
above send (serve's request loop dispatches one verb per turn, each its own send). Known limit:
a wrapper two levels deep in a loop is not seen, and the rule asks that the check precede the
loop, not that it was given the same parts; review holds the rest.

How to fix: compose every part first, call admitsAll with them and answer its refusal, then send
them in order.`,
	Run:        perPass(runMultipartSendUnchecked),
	ResultType: noResultType,
}

const spentBeforeCheckMsg = "a send or questions post spent before the whole check (project_multipart_send_unchecked): it uses the budget the check then judges the parts against; make the check first"

const multipartSendMsg = "a send in a loop with no whole check before it (project_multipart_send_unchecked): a limit can refuse a later part after earlier ones posted; call admitsAll with every part first"

func runMultipartSendUnchecked(pass *analysis.Pass) {
	if !ownedBy(pass.Pkg.Path(), teamchatEnginePkg) {
		return
	}
	var decls []*ast.FuncDecl
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				decls = append(decls, fd)
			}
		}
	}
	senders := wrappersOf(pass, decls, "send")
	posters := wrappersOf(pass, decls, "qpost")
	checkers := wrappersOf(pass, decls, "admitsAll")
	isSend := func(c *types.Func) bool { return isEngineNamed(c, "send") || senders[c] }
	isSpend := func(c *types.Func) bool { return isSend(c) || isEngineNamed(c, "qpost") || posters[c] }
	isCheck := func(c *types.Func) bool { return isEngineNamed(c, "admitsAll") || checkers[c] }
	for _, fd := range decls {
		judgeMultipartLoops(pass, fd, isSend, isCheck)
		judgeSpentBeforeCheck(pass, fd, isSpend, isCheck)
	}
}

// judgeSpentBeforeCheck reports, in a function that makes a whole check, each send or questions
// post (or a one-level wrapper of either) made before its first check: it spends the budget
// the check then judges the parts against (issue #506 review, the digest's thread openers).
func judgeSpentBeforeCheck(pass *analysis.Pass, fd *ast.FuncDecl, isSpend, isCheck func(*types.Func) bool) {
	first := token.NoPos
	var spends []*ast.CallExpr
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := calledFunc(pass, call)
		switch {
		case fn == nil:
		case isCheck(fn) && (first == token.NoPos || call.Pos() < first):
			first = call.Pos()
		case isSpend(fn):
			spends = append(spends, call)
		}
		return true
	})
	for _, call := range spends {
		if first != token.NoPos && call.Pos() < first {
			pass.Reportf(call.Pos(), "%s", spentBeforeCheckMsg)
		}
	}
}

// wrappersOf are the functions of decls, the engine method itself left out, whose bodies call
// the engine method name themselves: its one-level wrappers.
func wrappersOf(pass *analysis.Pass, decls []*ast.FuncDecl, name string) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for _, fd := range decls {
		fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
		if ok && !isEngineNamed(fn, name) && callsAny(pass, fd.Body, func(c *types.Func) bool { return isEngineNamed(c, name) }) {
			out[fn] = true
		}
	}
	return out
}

// judgeMultipartLoops reports each send inside a loop of fd that no whole check of fd precedes.
func judgeMultipartLoops(pass *analysis.Pass, fd *ast.FuncDecl, isSend, isCheck func(*types.Func) bool) {
	var checks []token.Pos
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if fn := calledFunc(pass, call); fn != nil && isCheck(fn) {
				checks = append(checks, call.Pos())
			}
		}
		return true
	})
	reported := map[*ast.CallExpr]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch loop := n.(type) {
		case *ast.ForStmt:
			body = loop.Body
		case *ast.RangeStmt:
			body = loop.Body
		default:
			return true
		}
		if checkedBefore(checks, n.Pos()) {
			return true
		}
		ast.Inspect(body, func(m ast.Node) bool {
			call, ok := m.(*ast.CallExpr)
			if !ok || reported[call] {
				return true
			}
			if fn := calledFunc(pass, call); fn != nil && isSend(fn) {
				reported[call] = true
				pass.Reportf(call.Pos(), "%s", multipartSendMsg)
			}
			return true
		})
		return true
	})
}

// checkedBefore is whether any check is at a position before pos.
func checkedBefore(checks []token.Pos, pos token.Pos) bool {
	for _, c := range checks {
		if c < pos {
			return true
		}
	}
	return false
}

// callsAny is whether body (its function literals included) calls a function match accepts.
func callsAny(pass *analysis.Pass, body *ast.BlockStmt, match func(*types.Func) bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if fn := calledFunc(pass, call); fn != nil && match(fn) {
				found = true
			}
		}
		return !found
	})
	return found
}

// isEngineNamed is whether fn is the method name of teamchat's engine's Engine type.
func isEngineNamed(fn *types.Func, name string) bool {
	if fn.Name() != name {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	recv := sig.Recv().Type()
	if p, isPtr := recv.(*types.Pointer); isPtr {
		recv = p.Elem()
	}
	named, isNamed := recv.(*types.Named)
	return isNamed && named.Obj().Name() == "Engine" && named.Obj().Pkg() != nil && ownedBy(named.Obj().Pkg().Path(), teamchatEnginePkg)
}
