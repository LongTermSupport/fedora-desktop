package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// PendingLossUnsettled forbids taking an item out of a seat store's pending list with no ledger
// entry and no receipt: the item must be bounced or owed, or handed to a caller that does.
var PendingLossUnsettled = &analysis.Analyzer{
	Name: "project_pending_loss_unsettled",
	Doc: `project_pending_loss_unsettled flags, outside teamchat's store package
(internal/teamchat/member/state) and outside test files, a function that takes items out of a
state.Store's Pending list and neither settles them nor hands them on.

A function removes items when it assigns a state.Store's Pending field (growth goes through
the store's AddPending, so every assignment is a removal or a rewrite), or calls a function of
its package that hands removed items on. It settles them when it calls the store's AddDropped
(the drop ledger) or AddOwed (a receipt to the sender), itself, in a function literal it holds,
or through a function of its package that does. It hands them on when it settles nothing and
one of its results is a []state.Pending, the items removed: its callers are then judged as
removers.

Plan 00267's rule is that no addressed message is discarded without a ledger entry and a
receipt: its sender sees it delivered or bounced. An item that leaves pending any other way is
gone with no one told. A coordinator's demotion took the questions room's items out of
pending with a log line and nothing else (DESIGN A row 48), so a human's question to the old
coordinator was lost unbounced.

Not flagged: package state, which owns the list; a test file. Known limit: the rule asks that
the removing function settle something, not that it settle each item it removed; review
holds the rest.

How to fix: bounce each removed item (the drop ledger and a bounced receipt to its sender),
or owe its delivered receipt where it was shown, before or after the removal in the same
function; or return the removed items to a caller that does.`,
	Run:        perPass(runPendingLossUnsettled),
	ResultType: noResultType,
}

const pendingLossMsg = "items taken out of a seat store's pending list with no drop-ledger entry and no receipt (project_pending_loss_unsettled): bounce or owe each one, or return them to a caller that does"

// pendingFn is one function's part in the rule: where it removes items itself, the functions
// of its package it calls (at each call), whether it settles by itself and whether it can hand
// removed items on.
type pendingFn struct {
	removals []token.Pos
	calls    map[*types.Func][]token.Pos
	settles  bool
	returns  bool
}

func runPendingLossUnsettled(pass *analysis.Pass) {
	if ownedBy(pass.Pkg.Path(), teamchatStatePkg) {
		return
	}
	fns := pendingFns(pass)
	settles := settlingFns(fns)
	handsOn := handingOn(fns, settles)
	for obj, fn := range fns {
		if settles[obj] || handsOn[obj] {
			continue
		}
		for _, pos := range removalsOf(fn, handsOn) {
			pass.Reportf(pos, "%s", pendingLossMsg)
		}
	}
}

// pendingFns are the package's functions outside its test files, each read.
func pendingFns(pass *analysis.Pass) map[*types.Func]*pendingFn {
	fns := map[*types.Func]*pendingFn{}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fd, isFn := decl.(*ast.FuncDecl)
			if !isFn || fd.Body == nil {
				continue
			}
			if obj, isFunc := pass.TypesInfo.Defs[fd.Name].(*types.Func); isFunc {
				fns[obj] = readPendingFn(pass, fd, obj)
			}
		}
	}
	return fns
}

// handingOn are the functions that hand removed items on: they remove, settle nothing and
// return a []state.Pending.
func handingOn(fns map[*types.Func]*pendingFn, settles map[*types.Func]bool) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for changed := true; changed; {
		changed = false
		for obj, fn := range fns {
			if out[obj] || settles[obj] || !fn.returns || len(removalsOf(fn, out)) == 0 {
				continue
			}
			out[obj], changed = true, true
		}
	}
	return out
}

// settlingFns are the functions that settle, by themselves or through a function of their
// package that does.
func settlingFns(fns map[*types.Func]*pendingFn) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for changed := true; changed; {
		changed = false
		for obj, fn := range fns {
			if out[obj] {
				continue
			}
			settled := fn.settles
			for callee := range fn.calls {
				settled = settled || out[callee]
			}
			if settled {
				out[obj], changed = true, true
			}
		}
	}
	return out
}

// removalsOf are fn's removals: its own assignments of Pending, and its calls of a function
// that hands removed items on.
func removalsOf(fn *pendingFn, handsOn map[*types.Func]bool) []token.Pos {
	out := append([]token.Pos{}, fn.removals...)
	for callee, at := range fn.calls {
		if handsOn[callee] {
			out = append(out, at...)
		}
	}
	slices.Sort(out)
	return out
}

// readPendingFn reads fd's body, function literals included.
func readPendingFn(pass *analysis.Pass, fd *ast.FuncDecl, obj *types.Func) *pendingFn {
	fn := &pendingFn{calls: map[*types.Func][]token.Pos{}, returns: returnsPending(obj)}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if isStorePending(pass, lhs) {
					fn.removals = append(fn.removals, x.Pos())
				}
			}
		case *ast.CallExpr:
			callee := calledFunc(pass, x)
			switch {
			case callee == nil:
			case isStoreCall(callee, "AddDropped") || isStoreCall(callee, "AddOwed"):
				fn.settles = true
			case callee.Pkg() == pass.Pkg:
				fn.calls[callee.Origin()] = append(fn.calls[callee.Origin()], x.Pos())
			}
		}
		return true
	})
	return fn
}

// isStorePending is whether e is the Pending field of a state.Store (or a pointer to one).
func isStorePending(pass *analysis.Pass, e ast.Expr) bool {
	sel, isSel := ast.Unparen(e).(*ast.SelectorExpr)
	if !isSel || sel.Sel.Name != "Pending" {
		return false
	}
	return isStateNamed(pass.TypesInfo.TypeOf(sel.X), "Store")
}

// isStoreCall is whether fn is the state.Store method name.
func isStoreCall(fn *types.Func, name string) bool {
	sig, isSig := fn.Type().(*types.Signature)
	return isSig && fn.Name() == name && sig.Recv() != nil && isStateNamed(sig.Recv().Type(), "Store")
}

// returnsPending is whether one of fn's results is a []state.Pending.
func returnsPending(fn *types.Func) bool {
	sig, isSig := fn.Type().(*types.Signature)
	if !isSig {
		return false
	}
	for r := range sig.Results().Variables() {
		if s, isSlice := r.Type().(*types.Slice); isSlice && isStateNamed(s.Elem(), "Pending") {
			return true
		}
	}
	return false
}

// isStateNamed is whether t (or what it points to) is the type name of teamchat's state package.
func isStateNamed(t types.Type, name string) bool {
	if p, isPtr := t.(*types.Pointer); isPtr {
		t = p.Elem()
	}
	named, isNamed := t.(*types.Named)
	if !isNamed {
		return false
	}
	obj := named.Obj()
	return obj.Name() == name && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), teamchatStatePkg)
}
