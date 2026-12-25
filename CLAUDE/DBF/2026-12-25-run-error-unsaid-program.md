# The program that changed a file for issue 762

Its text as run, for the [record](2026-12-25-run-error-unsaid.md). It is kept as evidence and is not a tool: it fits
`src-go/qa/rules/runerrorunsaid.go` only as that file stood just before `a3c2a2f0d`, which holds its result.

It makes what holds a run's error count only on a path that put the error there. Each replacement must match exactly the
number of times it names, or the program stops and writes nothing.

```python
"""Edit the rule: what holds the error counts only on a path that put it there."""

import pathlib
import sys

p = pathlib.Path(sys.argv[1])
t = p.read_text()


def ed(old: str, new: str, times: int = 1) -> None:
    global t
    if t.count(old) != times:
        sys.exit(f"wanted {times}, found {t.count(old)}: {old[:80]!r}")
    t = t.replace(old, new)


ed('"problem", "logError", "probeFailed"', '"problem", "logError", "failed", "probeFailed"')
ed(
    "	// made are the errors made from it, texts the strings, oks the results of a kind test.\n",
    "	// made are the errors and lists of errors made from it, texts the strings and lists of them,\n"
    "	// oks the results of a kind test.\n",
)
ed(
    "	// stated is whether a failure was stated since, without the error's text.\n	stated bool\n",
    "	// stated is whether a failure was stated since, without the error's text.\n	stated bool\n"
    "	// kept is whether the error was put in one of made or texts, which hold it only from there.\n	kept bool\n",
)
ed("rc.kindTest(as.Rhs[0])", "rc.kindTest(as.Rhs[0], true)")
ed("!rc.names(rhs) {", "!rc.names(rhs, true) {")
ed(
    "	if isError(t) {\n		rc.note(rc.made, lhs)\n	} else if basic,",
    "	if list, ok := t.Underlying().(*types.Slice); ok {\n		t = list.Elem()\n	}\n"
    "	if isError(t) {\n		rc.note(rc.made, lhs)\n	} else if basic,",
)
ed("func (rc *runCall) kindTest(e ast.Expr) bool {", "func (rc *runCall) kindTest(e ast.Expr, kept bool) bool {")
ed("func(a ast.Expr) bool { return rc.names(a) }) {\n		return false", "func(a ast.Expr) bool { return rc.names(a, kept) }) {\n		return false")
ed("func (rc *runCall) ownTest(call *ast.CallExpr) bool {\n	return rc.inOwn(call, rc.names, func", "func (rc *runCall) ownTest(call *ast.CallExpr, kept bool) bool {\n	return rc.inOwn(call, func(a ast.Node) bool { return rc.names(a, kept) }, func")
ed(
    "// isRunError is whether o is the error or an error made from it.\n"
    "func (rc *runCall) isRunError(o types.Object) bool { return o == rc.err || rc.made[o] }\n\n"
    "// names is whether n holds the error or an error made from it.\n"
    "func (rc *runCall) names(n ast.Node) bool { return rc.holds(n, rc.isRunError) }\n",
    "// isRunError is whether o is the error or, once the error was kept, an error made from it.\n"
    "func (rc *runCall) isRunError(o types.Object, kept bool) bool {\n	return o == rc.err || kept && rc.made[o]\n}\n\n"
    "// names is whether n holds the error or, once it was kept, an error made from it.\n"
    "func (rc *runCall) names(n ast.Node, kept bool) bool {\n"
    "	return rc.holds(n, func(o types.Object) bool { return rc.isRunError(o, kept) })\n}\n",
)
ed("// says is what cond says of the error when it has the value.\nfunc (rc *runCall) says(cond ast.Expr, value bool)", "// says is what cond says of the error when it has the value.\nfunc (rc *runCall) says(cond ast.Expr, value, kept bool)")
ed("return rc.says(e.X, !value)", "return rc.says(e.X, !value, kept)")
ed("return rc.binarySays(e, value)", "return rc.binarySays(e, value, kept)")
ed("return rc.callSays(e, value)", "return rc.callSays(e, value, kept)")
ed("binarySays(e *ast.BinaryExpr, value bool)", "binarySays(e *ast.BinaryExpr, value, kept bool)")
ed("rc.says(e.X, value), rc.says(e.Y, value)", "rc.says(e.X, value, kept), rc.says(e.Y, value, kept)")
ed("	if rc.names(e.X) {", "	if rc.names(e.X, kept) {")
ed("callSays(e *ast.CallExpr, value bool)", "callSays(e *ast.CallExpr, value, kept bool)")
ed("rc.kindTest(e) || rc.ownTest(e)", "rc.kindTest(e, kept) || rc.ownTest(e, kept)")
ed(
    "		if v := w.rc.says(cond, j == 0); !v.handled {\n"
    "			w.block(s, 0, runPath{set: p.set || v.set, stated: p.stated || v.ended})\n		}\n",
    "		v := w.rc.says(cond, j == 0, p.kept)\n		if v.handled || p.kept && w.rc.emptyList(cond, j == 0) {\n			continue\n		}\n"
    "		w.block(s, 0, runPath{set: p.set || v.set, stated: p.stated || v.ended, kept: p.kept})\n",
)
ed(
    "// node is the path after n, and whether",
    "// emptyList is whether cond, having the value, says that a list the error is kept in is empty: no\n"
    "// path that put the error there goes that way.\n"
    "func (rc *runCall) emptyList(cond ast.Expr, value bool) bool {\n"
    "	e, ok := ast.Unparen(cond).(*ast.BinaryExpr)\n"
    "	if !ok || value != (e.Op == token.EQL) || e.Op != token.EQL && e.Op != token.NEQ && e.Op != token.GTR {\n"
    "		return false\n	}\n"
    "	zero, isLit := ast.Unparen(e.Y).(*ast.BasicLit)\n"
    "	call, isCall := ast.Unparen(e.X).(*ast.CallExpr)\n"
    '	return isLit && zero.Value == "0" && isCall && namedCallee(call) == "len" &&\n'
    "		rc.holds(call, func(o types.Object) bool { return rc.made[o] || rc.texts[o] })\n}\n\n"
    "// node is the path after n, and whether",
)
ed("!w.returned(ret) &&", "!w.returned(ret, p) &&")
ed("	if w.stored(n) || w.handedOn(n) {", "	if w.stored(n, p) || w.handedOn(n, p) {")
ed("func(e ast.Expr) bool { return w.rc.names(e) }) {", "func(e ast.Expr) bool { return w.rc.names(e, p.kept) }) {")
ed("	return w.calls(n, p)\n", "	p.kept = p.kept || w.keeps(n)\n	return w.calls(n, p)\n")
ed(
    "// calls is the path after the calls in n",
    "// keeps is whether n puts the error in a variable of made or texts.\n"
    "func (w *unsaidWalk) keeps(n ast.Node) bool {\n"
    "	as, ok := n.(*ast.AssignStmt)\n"
    "	return ok && slices.ContainsFunc(as.Rhs, func(e ast.Expr) bool { return w.rc.names(e, false) }) &&\n"
    "		slices.ContainsFunc(as.Lhs, func(lhs ast.Expr) bool {\n"
    "			id, isID := lhs.(*ast.Ident)\n			if !isID {\n				return false\n			}\n"
    "			o := w.rc.pass.TypesInfo.ObjectOf(id)\n			return w.rc.made[o] || w.rc.texts[o]\n		})\n}\n\n"
    "// calls is the path after the calls in n",
)
ed("return w.rc.names(a) || p.set && w.rc.holds", "return w.rc.names(a, p.kept) || p.kept && w.rc.holds")
ed("returned(ret *ast.ReturnStmt) bool {\n	if len(ret.Results) > 0 {\n		return w.rc.names(ret)", "returned(ret *ast.ReturnStmt, p runPath) bool {\n	if len(ret.Results) > 0 {\n		return w.rc.names(ret, p.kept)")
ed("if w.rc.isRunError(o) {", "if w.rc.isRunError(o, p.kept) {")
ed("stored(n ast.Node) bool {\n	as, ok := n.(*ast.AssignStmt)\n	return ok && w.rc.names(as) &&", "stored(n ast.Node, p runPath) bool {\n	as, ok := n.(*ast.AssignStmt)\n	return ok && w.rc.names(as, p.kept) &&")
ed("handedOn(n ast.Node) bool {", "handedOn(n ast.Node, p runPath) bool {")
ed("return w.rc.names(send.Value)", "return w.rc.names(send.Value, p.kept)")
ed(
    "return ok && !w.rc.kindTest(call) && w.rc.inOwn(call, w.rc.names, func",
    "holds := func(a ast.Node) bool { return w.rc.names(a, p.kept) }\n	return ok && !w.rc.kindTest(call, p.kept) && w.rc.inOwn(call, holds, func",
)
p.write_text(t)
print("done")
```
