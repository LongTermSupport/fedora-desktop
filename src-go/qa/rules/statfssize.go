package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math/bits"

	"golang.org/x/tools/go/analysis"
)

// StatfsBlockSize flags a statfs block count sized by anything but the fragment size.
var StatfsBlockSize = &analysis.Analyzer{
	Name: "project_statfs_block_size",
	Doc: `project_statfs_block_size flags a product, quotient or shift (its compound assignment, and the
same arithmetic of math/big's Int and Float and of math/bits' Mul) of
a statfs block count (the Blocks, Bfree or Bavail of a syscall or golang.org/x/sys/unix
Statfs_t, read directly or through a variable it was assigned to) whose other side is not the
fragment size Frsize: Bsize, a size constant (a power of two from 512 up, or a multiple of 1000),
a size passed in, or nothing at all (a count divided as if it were bytes). A count already
multiplied by Frsize, a ratio of two counts and a scale that cannot be a size (100, 2) are not
flagged.

statfs counts f_blocks, f_bfree and f_bavail in units of f_frsize, the fragment size; f_bsize is
only the preferred I/O size. Where the two differ, a byte count sized by f_bsize is wrong by their
ratio, so a free-space check passes on a full disk or refuses work on an empty one (issue #657:
the speech-to-text recorder's freeKB multiplied Bavail by Bsize).

Not caught: a count carried into a struct field, a function result or another function before it
is sized; a size held in a variable assigned outside the file.

How to fix: read through internal/diskspace (diskspace.Statfs returns the total and free bytes,
sized by Frsize), or multiply by uint64(st.Frsize) after refusing Frsize <= 0. Read Bsize only to
size an I/O buffer.`,
	Run:        perPass(runStatfsBlockSize),
	ResultType: noResultType,
}

// statfsCompoundOps maps a compound assignment to the operator it applies.
var statfsCompoundOps = map[token.Token]token.Token{
	token.MUL_ASSIGN: token.MUL,
	token.QUO_ASSIGN: token.QUO,
	token.SHL_ASSIGN: token.SHL,
}

const statfsBlockSizeMessage = "a statfs block count is sized by something other than the fragment size (project_statfs_block_size); multiply by Frsize, or read through diskspace.Statfs"

func runStatfsBlockSize(pass *analysis.Pass) {
	for _, f := range pass.Files {
		s := statfsScope{pass: pass, values: assignedValues(pass, f)}
		ast.Inspect(f, func(n ast.Node) bool {
			if s.missizedNode(n) {
				pass.Reportf(n.Pos(), statfsBlockSizeMessage)
				return false
			}
			return true
		})
	}
}

// statfsScope answers what an expression of one file carries, following its variables through
// the values the file assigns them.
type statfsScope struct {
	pass   *analysis.Pass
	values map[types.Object][]ast.Expr
}

// missizedNode is whether n is a product, quotient or shift, or its compound assignment, that
// sizes a block count by something other than Frsize.
func (s statfsScope) missizedNode(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		return s.missized(n.Op, n.X, n.Y)
	case *ast.AssignStmt:
		op, ok := statfsCompoundOps[n.Tok]
		return ok && len(n.Lhs) == 1 && len(n.Rhs) == 1 && s.missized(op, n.Lhs[0], n.Rhs[0])
	case *ast.CallExpr:
		op, ok := s.wideOp(n)
		return ok && len(n.Args) == 2 && s.missized(op, n.Args[0], n.Args[1])
	}
	return false
}

// statfsWideOps maps the wide arithmetic of math/big and math/bits to the operator it applies to
// its two arguments.
var statfsWideOps = map[string]token.Token{
	"math/big.Mul":    token.MUL,
	"math/big.Quo":    token.QUO,
	"math/big.Div":    token.QUO,
	"math/big.Lsh":    token.SHL,
	"math/bits.Mul":   token.MUL,
	"math/bits.Mul32": token.MUL,
	"math/bits.Mul64": token.MUL,
}

// wideOp is the operator call applies, when it is the wide arithmetic of math/big (a method of
// big.Int or big.Float) or math/bits.
func (s statfsScope) wideOp(call *ast.CallExpr) (token.Token, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return token.ILLEGAL, false
	}
	fn, ok := s.pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil {
		return token.ILLEGAL, false
	}
	if fn.Pkg().Path() == "math/big" && !isBigNumberMethod(fn) {
		return token.ILLEGAL, false
	}
	op, ok := statfsWideOps[fn.Pkg().Path()+"."+fn.Name()]
	return op, ok
}

// missized is whether x op y sizes an unsized block count by something other than Frsize.
func (s statfsScope) missized(op token.Token, x, y ast.Expr) bool {
	if op == token.MUL {
		return (s.unsized(x) && !s.sizes(y)) || (s.unsized(y) && !s.sizes(x))
	}
	if op == token.QUO {
		return s.unsized(x) && !s.sizes(y)
	}
	return op == token.SHL && s.unsized(x) && !s.carries(y, isFrsizeField)
}

// unsized is whether e carries a block count and no Frsize.
func (s statfsScope) unsized(e ast.Expr) bool {
	return s.carries(e, isBlockCountField) && !s.carries(e, isFrsizeField)
}

// sizes is whether e may stand beside a block count: Frsize, another count (a ratio), or a scale
// that is not a size.
func (s statfsScope) sizes(e ast.Expr) bool {
	return s.carries(e, isFrsizeField) || s.carries(e, isBlockCountField) || s.isScale(e)
}

// isScale is whether e is an integer constant that cannot stand for a size: not a binary block
// size (a power of two from 512) and not a decimal unit (a multiple of 1000).
func (s statfsScope) isScale(e ast.Expr) bool {
	tv, ok := s.pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return false
	}
	v, exact := constant.Uint64Val(tv.Value)
	binarySize := v >= 512 && bits.OnesCount64(v) == 1
	decimalUnit := v >= 1000 && v%1000 == 0
	return exact && !binarySize && !decimalUnit
}

// carries is whether e reads a Statfs_t field that field accepts, directly or through a variable
// whose assigned values do.
func (s statfsScope) carries(e ast.Expr, field func(string) bool) bool {
	return s.carriesSeen(e, field, map[types.Object]bool{})
}

func (s statfsScope) carriesSeen(e ast.Expr, field func(string) bool, seen map[types.Object]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		switch n := n.(type) {
		case *ast.SelectorExpr:
			found = s.isStatfsField(n, field)
		case *ast.Ident:
			found = s.variableCarries(n, field, seen)
		}
		return !found
	})
	return found
}

// isStatfsField is whether sel reads a field of a Statfs_t that field accepts.
func (s statfsScope) isStatfsField(sel *ast.SelectorExpr, field func(string) bool) bool {
	selection := s.pass.TypesInfo.Selections[sel]
	if selection == nil || selection.Kind() != types.FieldVal || !field(selection.Obj().Name()) {
		return false
	}
	return receiverIs(selection.Recv(), "syscall", "Statfs_t") ||
		receiverIs(selection.Recv(), "golang.org/x/sys/unix", "Statfs_t")
}

// variableCarries is whether id names a variable one of whose assigned values carries the field.
func (s statfsScope) variableCarries(id *ast.Ident, field func(string) bool, seen map[types.Object]bool) bool {
	obj := s.pass.TypesInfo.Uses[id]
	if obj == nil || seen[obj] {
		return false
	}
	seen[obj] = true
	for _, v := range s.values[obj] {
		if s.carriesSeen(v, field, seen) {
			return true
		}
	}
	return false
}

// isBigNumberMethod is whether fn is a method of math/big's Int or Float.
func isBigNumberMethod(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	recv := sig.Recv().Type()
	return receiverIs(recv, "math/big", "Int") || receiverIs(recv, "math/big", "Float")
}

func isBlockCountField(name string) bool {
	return name == "Blocks" || name == "Bfree" || name == "Bavail"
}

func isFrsizeField(name string) bool { return name == "Frsize" }

// assignedValues is every value f assigns to each variable, by any assignment or a var
// declaration (a compound one records its operand, so n *= Frsize makes n carry Frsize).
func assignedValues(pass *analysis.Pass, f *ast.File) map[types.Object][]ast.Expr {
	values := map[types.Object][]ast.Expr{}
	ast.Inspect(f, func(n ast.Node) bool {
		lhs, rhs := assignedPairs(n)
		if len(lhs) != len(rhs) {
			return true
		}
		for i, target := range lhs {
			id, ok := target.(*ast.Ident)
			if !ok {
				continue
			}
			if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
				values[obj] = append(values[obj], rhs[i])
			}
		}
		return true
	})
	return values
}
