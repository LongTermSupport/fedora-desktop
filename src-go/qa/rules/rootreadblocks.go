package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"path"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// RootReadBlocks forbids an open through an os.Root that blocks on a FIFO at the name, a read of
// a file of an untrusted directory with no bound, and a by-name act on a path of a directory the
// function opened an os.Root on.
var RootReadBlocks = &analysis.Analyzer{
	Name: "project_root_read_blocks",
	Doc: `project_root_read_blocks flags, in non-test files, three ways a read of a directory another
party writes (a checkout a container writes) lets that party stop or redirect the host.

An open through an os.Root that waits for a FIFO's other end: os.Root's ReadFile and Open (but
Open("."), the root itself), and its OpenFile with flags (a constant expression, or a local the
function assigns one) that hold neither O_NONBLOCK, nor O_RDWR, nor O_CREATE with O_EXCL.

A read with no bound of a file opened there (os.Root's Open and OpenFile, os.OpenInRoot, the
module's fsx.OpenRegularIn and fsx.OpenDirIn, assigned to a local): the file handed to any call
but io.LimitReader, io.ReadFull, io.ReadAtLeast, io.CopyN and fsx.ReadUpTo (io.ReadAll, io.Copy,
a bufio reader, a helper of the package), or copied out by its WriteTo. A container plants a
sparse file of any size at no cost, and a whole read of it pushes the host into an out-of-memory
kill (Plan 00266 security review 3: readUpTo's io.ReadAll of every compose file).

A call that acts by name (project_checkout_path_seam's list: os.ReadFile, os.Open and the rest)
on a path built on a directory the same function opened an os.Root on (the directory itself, a
filepath or path Join or Clean of it, a concatenation starting with it, or a local assigned one):
the function knows the directory is untrusted, and the call follows a link the root would refuse.

A by-name read (os.ReadFile, os.Open, os.OpenFile) of a path in a checkout's git directory: one
whose pieces hold a ".git" piece, followed as project_checkout_path_seam follows a path (constants,
joins, concatenation, locals, a package function's result, and here also one result of a package
function returning several). The prompt's git-fetch-age read the config, the .git file and the
commondir so, in whatever checkout the shell is in, which a container writes: a FIFO there hung
the prompt and a sparse file pushed it towards an out-of-memory kill (Plan 00266 review 4, item 3).

Not caught, for the last three: a file or directory held in a field or returned to a caller, a
directory listing (ReadDir) of any length, a by-name read of a checkout path that holds no
".git" piece in a function that opens no root, and a git directory found at run time with no
".git" in its making.

Why the first: an os.Root is chosen because its directory is not trusted: a checkout a container writes as its
own. A check of the name's type (Lstat) and the open are two steps, so a container can put a
FIFO at the name in between; a read-only or write-only open of a FIFO waits until something
opens its other end, which nothing does, and an unattended restore hangs for ever with no
timeout (Plan 00266 security review 2, N1: readPinned's Lstat then ReadFile).

Not caught: flags the function does not spell (a parameter, a field); an open through a wrapper
of os.Root.

How to fix: open with O_RDONLY|O_NONBLOCK (O_NONBLOCK makes the open of a FIFO return at
once), then judge the file opened, not the name: f.Stat must be a regular file (or the
directory asked for), and the same file the name's Lstat was (os.SameFile). Read from that
file, under a bound. internal/fsx's ReadRegularIn does all of it (OpenRegularIn, then ReadUpTo).
A by-name call goes through the *os.Root instead.`,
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
	funcs := packageFuncs(pass)
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			rootReadUnbounded(pass, fd.Body)
			rootReadByName(pass, fd.Body)
			gitReadByName(pass, pathWalk{pass: pass, body: fd.Body, funcs: funcs, mark: gitDirPath, tuples: true})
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

const rootReadUnboundedMsg = "%s reads %s, a file in an untrusted directory, with no bound: a container can plant a sparse file of any size " +
	"there and push the host into an out-of-memory kill (project_root_read_blocks): read it with fsx.ReadUpTo (or through io.LimitReader), " +
	"so a file over the bound is refused"

const rootReadByNameMsg = "%s opens a path in %s by name, past its os.Root, so it follows a link a container put there " +
	"(project_root_read_blocks): act through the *os.Root the function opened"

// rootOpens are the opens whose file is in an untrusted directory: package, receiver, name.
var rootOpens = [][3]string{
	{"os", "Root", "Open"},
	{"os", "Root", "OpenFile"},
	{"os", "", "OpenInRoot"},
	{"internal/fsx", "", "OpenRegularIn"},
	{"internal/fsx", "", "OpenDirIn"},
}

// boundedReaders are the calls a file of an untrusted directory may be handed to: each reads
// no more than a bound its caller gives.
var boundedReaders = [][3]string{
	{"io", "", "LimitReader"},
	{"io", "", "ReadFull"},
	{"io", "", "ReadAtLeast"},
	{"io", "", "CopyN"},
	{"internal/fsx", "", "ReadUpTo"},
}

// isFunc is whether fn is one of table's rows (a package given as "internal/x" matches any
// module's internal/x).
func isFunc(fn *types.Func, table [][3]string) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	recv := ""
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		t := sig.Recv().Type()
		if ptr, isPtr := t.(*types.Pointer); isPtr {
			t = ptr.Elem()
		}
		if named, isNamed := t.(*types.Named); isNamed {
			recv = named.Obj().Name()
		}
	}
	path := fn.Pkg().Path()
	for _, row := range table {
		pkgMatches := path == row[0] || strings.HasPrefix(row[0], "internal/") && strings.HasSuffix(path, "/"+row[0]) || path == "fix/"+row[0]
		if pkgMatches && recv == row[1] && fn.Name() == row[2] {
			return true
		}
	}
	return false
}

// funcLabel is how a report names a function: package.Name, or package.Type.Name for a method.
func funcLabel(fn *types.Func) string {
	if fn == nil || fn.Pkg() == nil {
		return "a function value"
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		t := sig.Recv().Type()
		if ptr, isPtr := t.(*types.Pointer); isPtr {
			t = ptr.Elem()
		}
		if named, isNamed := t.(*types.Named); isNamed {
			return fn.Pkg().Name() + "." + named.Obj().Name() + "." + fn.Name()
		}
	}
	return fn.Pkg().Name() + "." + fn.Name()
}

// rootReadUnbounded reports a file body opened in an untrusted directory (rootOpens) handed to
// any call but a bounded reader, or copied out whole by its WriteTo method. A method of the file
// itself (Close, Stat, a Read into a buffer of fixed size) is no unbounded read.
func rootReadUnbounded(pass *analysis.Pass, body *ast.BlockStmt) {
	opened := openedFiles(pass, body)
	if len(opened) == 0 {
		return
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if name, unbounded := readsUnbounded(pass, call, opened); unbounded {
				pass.Reportf(call.Pos(), rootReadUnboundedMsg, funcLabel(calledFunc(pass, call)), name)
			}
		}
		return true
	})
}

// openedFiles are the variables body assigns the file of a rootOpens call.
func openedFiles(pass *analysis.Pass, body *ast.BlockStmt) map[types.Object]bool {
	opened := map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || len(as.Lhs) == 0 {
			return true
		}
		call, isCall := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
		if !isCall || !isFunc(calledFunc(pass, call), rootOpens) || !opensToRead(pass, body, call) {
			return true
		}
		if id, isIdent := as.Lhs[0].(*ast.Ident); isIdent && pass.TypesInfo.ObjectOf(id) != nil {
			opened[pass.TypesInfo.ObjectOf(id)] = true
		}
		return true
	})
	return opened
}

// oWronly is O_WRONLY as Linux numbers it.
const oWronly = 0x1

// opensToRead is whether a rootOpens call opens a file of the directory to read: not the root's
// own directory (Open(".")), and not an OpenFile whose flags write only or create the file
// exclusively (a new, empty file of the caller's own).
func opensToRead(pass *analysis.Pass, body *ast.BlockStmt, call *ast.CallExpr) bool {
	fn := calledFunc(pass, call)
	if len(call.Args) > 0 && isDot(pass, call.Args[0]) && isFunc(fn, [][3]string{{"os", "Root", "Open"}}) {
		return false
	}
	if !isFunc(fn, [][3]string{{"os", "Root", "OpenFile"}}) || len(call.Args) < 2 {
		return true
	}
	flags := call.Args[1]
	exclusive := holdsBit(pass, body, flags, oCreat) && holdsBit(pass, body, flags, oExcl)
	return !exclusive && !holdsBit(pass, body, flags, oWronly)
}

// readsUnbounded is the name of an opened file call reads with no bound: its WriteTo, or any
// call but a bounded reader it is handed to.
func readsUnbounded(pass *analysis.Pass, call *ast.CallExpr, opened map[types.Object]bool) (string, bool) {
	isOpened := func(e ast.Expr) (string, bool) {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return "", false
		}
		return id.Name, opened[pass.TypesInfo.ObjectOf(id)]
	}
	if sel, isSel := call.Fun.(*ast.SelectorExpr); isSel && sel.Sel.Name == "WriteTo" {
		if name, found := isOpened(sel.X); found {
			return name, true
		}
	}
	if isFunc(calledFunc(pass, call), boundedReaders) {
		return "", false
	}
	for _, arg := range call.Args {
		if name, found := isOpened(arg); found {
			return name, true
		}
	}
	return "", false
}

// rootReadByName reports, in a body that opens an os.Root on a directory (os.OpenRoot, or
// os.OpenInRoot's directory), a call that acts on a path in that directory by name
// (checkoutPathCalls): the body knows the directory is untrusted, and the call goes past the
// root it opened.
func rootReadByName(pass *analysis.Pass, body *ast.BlockStmt) {
	dirs := map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		fn := calledFunc(pass, call)
		if !isPkgFunc(fn, "os", "OpenRoot") && !isPkgFunc(fn, "os", "OpenInRoot") {
			return true
		}
		if id, isIdent := ast.Unparen(call.Args[0]).(*ast.Ident); isIdent && pass.TypesInfo.ObjectOf(id) != nil {
			dirs[pass.TypesInfo.ObjectOf(id)] = true
		}
		return true
	})
	if len(dirs) == 0 {
		return
	}
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := calledFunc(pass, call)
		name, acts := checkoutPathCall(fn)
		if !acts || isPkgFunc(fn, "os", "OpenRoot") {
			return true
		}
		for _, arg := range call.Args {
			if dir, found := pathIn(pass, body, arg, dirs, 0); found {
				pass.Reportf(call.Pos(), rootReadByNameMsg, name, dir)
				return true
			}
		}
		return true
	})
}

// pathIn is the name of the directory of dirs a path expression is built on: the directory
// itself, a filepath or path Join or Clean of it, a concatenation starting with it, or a local
// the body assigns one of these.
func pathIn(pass *analysis.Pass, body *ast.BlockStmt, e ast.Expr, dirs map[types.Object]bool, depth int) (string, bool) {
	const maxDepth = 4
	if depth > maxDepth {
		return "", false
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		obj := pass.TypesInfo.ObjectOf(x)
		if dirs[obj] {
			return x.Name, true
		}
		if v, isVar := obj.(*types.Var); isVar {
			return pathInLocal(pass, body, v, dirs, depth)
		}
	case *ast.BinaryExpr:
		return pathIn(pass, body, x.X, dirs, depth+1)
	case *ast.CallExpr:
		fn := calledFunc(pass, x)
		joins := isPkgFunc(fn, filepathPkg, "Join") || isPkgFunc(fn, "path", "Join") ||
			isPkgFunc(fn, filepathPkg, "Clean") || isPkgFunc(fn, "path", "Clean")
		if joins && len(x.Args) > 0 {
			return pathIn(pass, body, x.Args[0], dirs, depth+1)
		}
	}
	return "", false
}

// pathInLocal is pathIn of what body assigns the local v.
func pathInLocal(pass *analysis.Pass, body *ast.BlockStmt, v *types.Var, dirs map[types.Object]bool, depth int) (string, bool) {
	dir, found := "", false
	ast.Inspect(body, func(n ast.Node) bool {
		as, isAssign := n.(*ast.AssignStmt)
		if found || !isAssign || len(as.Lhs) != len(as.Rhs) {
			return !found
		}
		for i, l := range as.Lhs {
			if id, isIdent := l.(*ast.Ident); isIdent && pass.TypesInfo.ObjectOf(id) == v {
				dir, found = pathIn(pass, body, as.Rhs[i], dirs, depth+1)
			}
		}
		return !found
	})
	return dir, found
}

// gitByNameReads are the calls that read a path by name and follow a link or wait on a FIFO there.
var gitByNameReads = [][2]string{{"os", "ReadFile"}, {"os", "Open"}, {"os", "OpenFile"}}

const gitReadByNameMsg = "%s reads %s by name, a file of a checkout's git directory, which a container can make a FIFO, a link or a " +
	"sparse file of any size (project_root_read_blocks): open the directory with os.OpenRoot and read with fsx.ReadRegularIn under a bound"

// gitReadByName reports a by-name read whose path w finds in a git directory.
func gitReadByName(pass *analysis.Pass, w pathWalk) {
	ast.Inspect(w.body, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall || len(call.Args) == 0 {
			return true
		}
		fn := calledFunc(pass, call)
		if fn == nil || fn.Pkg() == nil || !slices.Contains(gitByNameReads, [2]string{fn.Pkg().Path(), fn.Name()}) {
			return true
		}
		if rel, found := w.rel(call.Args[0], 0); found {
			pass.Reportf(call.Pos(), gitReadByNameMsg, "os."+fn.Name(), rel)
		}
		return true
	})
}

// gitDirPath is the joined pieces from a ".git" piece on, or false when none is one.
func gitDirPath(pieces []string) (string, bool) {
	for i, p := range pieces {
		for _, part := range strings.Split(path.Clean(p), "/") {
			if part == ".git" {
				at := strings.Index(p, ".git")
				return path.Join(slices.Concat([]string{p[at:]}, pieces[i+1:])...), true
			}
		}
	}
	return "", false
}
