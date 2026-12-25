package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// cutShortMethod is the kit Result's one answer for both runner verdicts: an error, or nil.
const cutShortMethod = "CutShort"

// The verdict fields of a Result, each half of what CutShort answers for.
const (
	timedOutField = "TimedOut"
	leftoverField = "Leftover"
)

// cutShortAsk is one question put to a Result, by its base key, and where: CutShort, which answers
// for both runner verdicts, or one of the verdict fields.
type cutShortAsk struct {
	base  string
	at    token.Pos
	about string
}

// cutShortSpan is a part of a function that is reached only after ask found no cut-short run:
// CutShort answered nil, or the verdict field was false.
type cutShortSpan struct {
	ask      cutShortAsk
	from, to token.Pos
}

// cutShortBinds is, for a condition, the error variables that hold the answer of a CutShort asked
// right before it.
type cutShortBinds map[types.Object]cutShortAsk

// cutShortFinder collects the spans of one function.
type cutShortFinder struct {
	pass  *analysis.Pass
	spans []cutShortSpan
}

// cutShortSpans is every span of body reached only after a question found no cut-short run. A function with a
// goto has none: a jump could pass the question.
func cutShortSpans(pass *analysis.Pass, body *ast.BlockStmt) []cutShortSpan {
	if hasBranch(body, token.GOTO) {
		return nil
	}
	f := &cutShortFinder{pass: pass}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BlockStmt:
			f.list(n.List, n.End())
		case *ast.CaseClause:
			f.list(n.Body, n.End())
		case *ast.CommClause:
			f.list(n.Body, n.End())
		case *ast.ForStmt:
			if n.Cond != nil {
				f.add(f.nilWhen(n.Cond, true, nil), n.Body.Pos(), n.Body.End())
			}
		case *ast.BinaryExpr:
			f.shortCircuit(n, nil)
		}
		return true
	})
	return f.spans
}

// hasBranch is whether body holds a branch statement of one of the kinds.
func hasBranch(body ast.Node, kinds ...token.Token) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if b, ok := n.(*ast.BranchStmt); ok {
			for _, k := range kinds {
				found = found || b.Tok == k
			}
		}
		return !found
	})
	return found
}

func (f *cutShortFinder) add(asks []cutShortAsk, from, to token.Pos) {
	for _, a := range asks {
		f.spans = append(f.spans, cutShortSpan{ask: a, from: from, to: to})
	}
}

// list finds the spans of the if and switch statements of one statement list, which ends at end.
func (f *cutShortFinder) list(stmts []ast.Stmt, end token.Pos) {
	var before ast.Stmt
	for _, s := range stmts {
		switch s := s.(type) {
		case *ast.IfStmt:
			asks := f.ifSpans(s, f.binds(before, s.Init))
			if leavesList(s.Body.List, false) {
				f.add(asks, s.End(), end)
			}
		case *ast.SwitchStmt:
			if s.Tag == nil {
				f.switchSpans(s, f.binds(before, s.Init), end)
			}
		}
		before = s
	}
}

// ifSpans finds the spans inside s, and gives the questions answered nil where its condition is
// false.
func (f *cutShortFinder) ifSpans(s *ast.IfStmt, binds cutShortBinds) []cutShortAsk {
	f.condition(s.Cond, binds)
	f.add(f.nilWhen(s.Cond, true, binds), s.Body.Pos(), s.Body.End())
	asks := f.nilWhen(s.Cond, false, binds)
	if s.Else != nil {
		f.add(asks, s.Else.Pos(), s.Else.End())
	}
	if next, ok := s.Else.(*ast.IfStmt); ok {
		f.ifSpans(next, f.binds(nil, next.Init))
	}
	return asks
}

// switchSpans finds the spans of a switch with no tag, whose cases are conditions tried in order.
// What follows the switch is reached through any case that does not leave, so it is a span only
// when the asking case and all before it leave.
func (f *cutShortFinder) switchSpans(s *ast.SwitchStmt, binds cutShortBinds, end token.Pos) {
	allLeave := true
	for _, stmt := range s.Body.List {
		clause, ok := stmt.(*ast.CaseClause)
		if !ok {
			return
		}
		allLeave = allLeave && leavesList(clause.Body, true)
		for _, cond := range clause.List {
			f.condition(cond, binds)
			asks := f.nilWhen(cond, false, binds)
			f.add(asks, cond.End(), clause.Colon)
			if !hasBranch(clause, token.FALLTHROUGH) {
				f.add(asks, clause.End(), s.Body.End())
			}
			if allLeave {
				f.add(asks, s.End(), end)
			}
		}
	}
}

// condition finds the spans inside a condition whose error variables binds names.
func (f *cutShortFinder) condition(cond ast.Expr, binds cutShortBinds) {
	if len(binds) == 0 {
		return
	}
	ast.Inspect(cond, func(n ast.Node) bool {
		if e, ok := n.(*ast.BinaryExpr); ok {
			f.shortCircuit(e, binds)
		}
		return true
	})
}

// shortCircuit adds the right side of && and ||, evaluated only when the left did not decide.
func (f *cutShortFinder) shortCircuit(e *ast.BinaryExpr, binds cutShortBinds) {
	if e.Op == token.LAND || e.Op == token.LOR {
		f.add(f.nilWhen(e.X, e.Op == token.LAND, binds), e.Y.Pos(), e.Y.End())
	}
}

// verdictAsk is the question a verdict field read as a condition asks.
func verdictAsk(pass *analysis.Pass, sel *ast.SelectorExpr) []cutShortAsk {
	if sel.Sel.Name != timedOutField && sel.Sel.Name != leftoverField {
		return nil
	}
	base, keyed, ok := fieldOperand(pass, sel)
	if !ok || !keyed {
		return nil
	}
	return []cutShortAsk{{base: base, at: sel.X.Pos(), about: sel.Sel.Name}}
}

// nilWhen is the questions that found no cut-short run whenever cond is value.
func (f *cutShortFinder) nilWhen(cond ast.Expr, value bool, binds cutShortBinds) []cutShortAsk {
	switch e := ast.Unparen(cond).(type) {
	case *ast.SelectorExpr:
		if !value {
			return verdictAsk(f.pass, e)
		}
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			return f.nilWhen(e.X, !value, binds)
		}
	case *ast.BinaryExpr:
		both, equal := token.LOR, token.NEQ
		if value {
			both, equal = token.LAND, token.EQL
		}
		if e.Op == both {
			// Only "both true" and "both false" say something of each side.
			return append(f.nilWhen(e.X, value, binds), f.nilWhen(e.Y, value, binds)...)
		}
		if e.Op == equal {
			return f.comparedWithNil(e, binds)
		}
	}
	return nil
}

// comparedWithNil is the question whose answer e compares with nil, if it is one.
func (f *cutShortFinder) comparedWithNil(e *ast.BinaryExpr, binds cutShortBinds) []cutShortAsk {
	answer := e.X
	if f.pass.TypesInfo.Types[e.X].IsNil() {
		answer = e.Y
	} else if !f.pass.TypesInfo.Types[e.Y].IsNil() {
		return nil
	}
	if a, ok := askedCutShort(f.pass, answer); ok {
		return []cutShortAsk{a}
	}
	if id, ok := ast.Unparen(answer).(*ast.Ident); ok {
		if a, bound := binds[f.pass.TypesInfo.ObjectOf(id)]; bound {
			return []cutShortAsk{a}
		}
	}
	return nil
}

// binds is the answers held by variables at a statement's condition: from the statement right
// before it, unless the statement's own init gives the variable another value, and from the init.
func (f *cutShortFinder) binds(before, init ast.Stmt) cutShortBinds {
	held := cutShortBinds{}
	for _, s := range []ast.Stmt{before, init} {
		as, ok := s.(*ast.AssignStmt)
		if !ok {
			// Another kind of init (a call, x++) may set the variable where this cannot see it.
			if s != nil {
				clear(held)
			}
			continue
		}
		for _, lhs := range as.Lhs {
			if id, isIdent := lhs.(*ast.Ident); isIdent {
				delete(held, f.pass.TypesInfo.ObjectOf(id))
			}
		}
		if len(as.Lhs) != 1 || len(as.Rhs) != 1 {
			continue
		}
		id, isIdent := as.Lhs[0].(*ast.Ident)
		a, asked := askedCutShort(f.pass, as.Rhs[0])
		if isIdent && asked && id.Name != "_" {
			held[f.pass.TypesInfo.ObjectOf(id)] = a
		}
	}
	return held
}

// askedCutShort is the question expr asks, when it is a call of a Result's CutShort.
func askedCutShort(pass *analysis.Pass, expr ast.Expr) (cutShortAsk, bool) {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return cutShortAsk{}, false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != cutShortMethod || !isProcResult(pass.TypesInfo.TypeOf(sel.X)) {
		return cutShortAsk{}, false
	}
	base, keyed := resultKey(pass, sel.X)
	return cutShortAsk{base: base, at: sel.X.Pos(), about: cutShortMethod}, keyed
}

// leavesList is whether control never runs off the end of stmts into what follows the statement
// that holds them. In a switch a break only leaves the switch, so there it does not count.
func leavesList(stmts []ast.Stmt, inSwitch bool) bool {
	if len(stmts) == 0 {
		return false
	}
	if inSwitch {
		for _, s := range stmts {
			if hasBranch(s, token.BREAK) {
				return false
			}
		}
	}
	switch last := stmts[len(stmts)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return last.Tok == token.BREAK || last.Tok == token.CONTINUE
	}
	return false
}

// notCutShort is whether a read of base at pos, of the value key names, is reached only after
// CutShort answered nil for that same value, or both of its verdict fields were false.
func (r *resultUses) notCutShort(base, key string, pos token.Pos) bool {
	said := map[string]bool{}
	for _, s := range r.spans {
		if s.ask.base == base && s.from <= pos && pos < s.to && r.sameValue(s.ask, key, pos) {
			said[s.ask.about] = true
		}
	}
	return said[cutShortMethod] || (said[timedOutField] && said[leftoverField])
}

// sameValue is whether ask, on every way to the read at pos, asked about the value key names: no
// assignment lies between them, and a loop that brings a later value back to the read brings it
// past ask too.
func (r *resultUses) sameValue(ask cutShortAsk, key string, pos token.Pos) bool {
	here := r.keyAt(ask.base, pos)
	if r.keyAt(ask.base, ask.at) != here {
		return false
	}
	if key == here {
		return true
	}
	for _, at := range r.assigned[ask.base] {
		if at <= pos || resultKeyAt(ask.base, at) != key {
			continue
		}
		for _, l := range r.loops {
			if inSpan(l, pos) && inSpan(l, at) && !inSpan(l, ask.at) {
				return false
			}
		}
	}
	return true
}

func inSpan(span [2]token.Pos, pos token.Pos) bool { return span[0] <= pos && pos < span[1] }

// handsOnAsked is whether fd gives its caller a Result only with its answer: after CutShort
// answered nil or both verdicts were false, with that answer beside it, or with an error that is
// not nil.
func handsOnAsked(pass *analysis.Pass, uses *resultUses, fd *ast.FuncDecl) bool {
	asked, silent := false, false
	var stack []ast.Node
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		if ret, ok := n.(*ast.ReturnStmt); ok {
			answer := returnedAnswer(pass, uses, ret, stack)
			asked = asked || answer == answerGiven
			silent = silent || answer == answerMissing
		}
		stack = append(stack, n)
		return true
	})
	return asked && !silent
}

// returnAnswer is what a return says of the Result it hands on.
type returnAnswer int

const (
	answerNoResult returnAnswer = iota
	answerGiven
	answerMissing
	withError
)

// returnedAnswer judges one return statement, whose enclosing nodes are stack.
func returnedAnswer(pass *analysis.Pass, uses *resultUses, ret *ast.ReturnStmt, stack []ast.Node) returnAnswer {
	if len(ret.Results) == 0 {
		// A bare return of named results hands on whatever they hold.
		return answerMissing
	}
	for _, r := range ret.Results {
		t := pass.TypesInfo.TypeOf(r)
		if _, isTuple := t.(*types.Tuple); isTuple {
			return answerMissing
		}
		if _, isLit := ast.Unparen(r).(*ast.CompositeLit); isLit || !isProcResult(t) {
			continue
		}
		base, keyed := resultKey(pass, r)
		if keyed && (uses.notCutShort(base, uses.keyAt(base, r.Pos()), r.Pos()) || answerBeside(pass, uses, ret, base)) {
			return answerGiven
		}
		if returnsAnError(pass, ret, stack) {
			return withError
		}
		return answerMissing
	}
	return answerNoResult
}

// answerBeside is whether ret also returns the answer of CutShort for the value of base it returns.
func answerBeside(pass *analysis.Pass, uses *resultUses, ret *ast.ReturnStmt, base string) bool {
	for _, r := range ret.Results {
		if a, ok := askedCutShort(pass, r); ok && a.base == base && uses.keyAt(base, a.at) == uses.keyAt(base, ret.Pos()) {
			return true
		}
	}
	return false
}

// madeError is whether expr is an error that cannot be nil: fmt.Errorf, errors.New, the address of
// a literal, or a variable this package declares with one of these and never sets again.
func madeError(pass *analysis.Pass, expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.CallExpr:
		fn := calledFunc(pass, e)
		return fn != nil && (fn.FullName() == "fmt.Errorf" || fn.FullName() == "errors.New")
	case *ast.UnaryExpr:
		_, isLit := e.X.(*ast.CompositeLit)
		return e.Op == token.AND && isLit
	case *ast.Ident:
		obj := pass.TypesInfo.ObjectOf(e)
		made, ok := packageVarValues(pass)[obj]
		return ok && madeError(pass, made) && !setAgain(pass, obj)
	}
	return false
}

// setAgain is whether anything in the package assigns to obj after its declaration, or takes its
// address.
func setAgain(pass *analysis.Pass, obj types.Object) bool {
	isObj := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && pass.TypesInfo.ObjectOf(id) == obj
	}
	found := false
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				found = found || slices.ContainsFunc(n.Lhs, isObj)
			case *ast.RangeStmt:
				found = found || isObj(n.Key) || isObj(n.Value)
			case *ast.UnaryExpr:
				found = found || n.Op == token.AND && isObj(n.X)
			}
			return !found
		})
	}
	return found
}

// returnsAnError is whether ret's last result is an error that is not nil: one madeError knows, or
// the variable the if statement around it, holding only ret, has just found not nil.
func returnsAnError(pass *analysis.Pass, ret *ast.ReturnStmt, stack []ast.Node) bool {
	last := ast.Unparen(ret.Results[len(ret.Results)-1])
	if madeError(pass, last) {
		return true
	}
	id, ok := last.(*ast.Ident)
	if !ok || len(stack) < 2 {
		return false
	}
	block, inBlock := stack[len(stack)-1].(*ast.BlockStmt)
	cond, inIf := stack[len(stack)-2].(*ast.IfStmt)
	if !inBlock || !inIf || cond.Body != block || len(block.List) != 1 {
		return false
	}
	test, ok := ast.Unparen(cond.Cond).(*ast.BinaryExpr)
	if !ok || test.Op != token.NEQ || !pass.TypesInfo.Types[test.Y].IsNil() {
		return false
	}
	tested, ok := ast.Unparen(test.X).(*ast.Ident)
	return ok && pass.TypesInfo.ObjectOf(tested) == pass.TypesInfo.ObjectOf(id)
}
