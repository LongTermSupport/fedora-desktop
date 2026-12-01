package rules

import (
	"go/ast"
	"go/constant"

	"golang.org/x/tools/go/analysis"
)

// RootReadBlocks forbids an open through an os.Root that blocks on a FIFO at the name.
var RootReadBlocks = &analysis.Analyzer{
	Name: "project_root_read_blocks",
	Doc: `project_root_read_blocks flags, in non-test files, an open through an os.Root that waits
for a FIFO's other end: os.Root's ReadFile and Open (but Open("."), the root itself), and its
OpenFile with flags (a constant expression, or a local the function assigns one) that hold
neither O_NONBLOCK, nor O_RDWR, nor O_CREATE with O_EXCL.

An os.Root is chosen because its directory is not trusted: a checkout a container writes as its
own. A check of the name's type (Lstat) and the open are two steps, so a container can put a
FIFO at the name in between; a read-only or write-only open of a FIFO waits until something
opens its other end, which nothing does, and an unattended restore hangs for ever with no
timeout (Plan 00266 security review 2, N1: readPinned's Lstat then ReadFile).

Not caught: flags the function does not spell (a parameter, a field); an open through a wrapper
of os.Root.

How to fix: open with O_RDONLY|O_NONBLOCK (O_NONBLOCK makes the open of a FIFO return at
once), then judge the file opened, not the name: f.Stat must be a regular file (or the
directory asked for), and the same file the name's Lstat was (os.SameFile). Read from that
file. internal/fsx's OpenRegularIn does all of it.`,
	Run:        perPass(runRootReadBlocks),
	ResultType: noResultType,
}

const rootReadBlocksMsg = "%s can wait for ever: a container can put a FIFO at the name, and an open without O_NONBLOCK waits " +
	"for its other end (project_root_read_blocks): open with O_RDONLY|O_NONBLOCK and refuse what f.Stat says is not a " +
	"regular file (fsx.OpenRegularIn)"

// rootReads are os.Root's reading opens; a flags index of -1 always blocks on a FIFO.
var rootReads = []tempCall{
	{"os", "Root", "ReadFile", 0, -1},
	{"os", "Root", "Open", 0, -1},
	{"os", "Root", "OpenFile", 0, 1},
}

// oNonblock and oRdwr are O_NONBLOCK and O_RDWR as Linux numbers them.
const (
	oNonblock = 0x800
	oRdwr     = 0x2
)

func runRootReadBlocks(pass *analysis.Pass) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				call, isCall := n.(*ast.CallExpr)
				if !isCall {
					return true
				}
				c, found := matchTempCall(calledFunc(pass, call), rootReads)
				if found && rootReadWaits(pass, fd.Body, c, call) {
					pass.Reportf(call.Pos(), rootReadBlocksMsg, tempCallName(c))
				}
				return true
			})
		}
	}
}

// rootReadWaits is whether call (a row of rootReads) can wait on a FIFO at its name.
func rootReadWaits(pass *analysis.Pass, body *ast.BlockStmt, c tempCall, call *ast.CallExpr) bool {
	if len(call.Args) == 0 || isDot(pass, call.Args[0]) {
		return false
	}
	if c.flags < 0 {
		return true
	}
	if c.flags >= len(call.Args) {
		return false
	}
	flags := call.Args[c.flags]
	spelled := anyAssigned(pass, body, flags, 0, func(expr ast.Expr) bool {
		tv, has := pass.TypesInfo.Types[expr]
		return has && tv.Value != nil
	})
	if !spelled || holdsBit(pass, body, flags, oCreat) && holdsBit(pass, body, flags, oExcl) {
		return false
	}
	return !holdsBit(pass, body, flags, oNonblock) && !holdsBit(pass, body, flags, oRdwr)
}

// isDot is whether e is the constant ".", the root's own directory, which no one can replace.
func isDot(pass *analysis.Pass, e ast.Expr) bool {
	tv, ok := pass.TypesInfo.Types[e]
	return ok && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == "."
}
