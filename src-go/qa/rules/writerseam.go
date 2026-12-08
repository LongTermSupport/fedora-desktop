package rules

import (
	"fmt"
	"go/ast"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// WriterSeamInPlace forbids handing on, as a value, a function that writes the file it is given
// in place.
var WriterSeamInPlace = &analysis.Analyzer{
	Name: "project_writer_seam_in_place",
	Doc: `project_writer_seam_in_place flags, in non-test files, a function used as a value (wired
into a struct field, passed as an argument, assigned) that writes the path it is given in place:
truncates it, then writes.

A write in place is os.WriteFile, os.Create, os.Root's WriteFile or Create, or os.OpenFile,
os.Root's OpenFile, unix.Open, unix.Openat or syscall.Open with O_TRUNC in their flags, at a path
that is one of the function's parameters (a filepath.Clean around it taken off); or a call of a
function that does so with that parameter (a fact, so a helper of any package counts). A function
literal not called where it stands is judged the same way.

A writer handed on is a seam: the code that calls it chooses the path, and cannot know whether
another process reads that file, or writes it, at the same time. A file truncated and then
written is empty, then partial, for a while; two writers truncating it at once leave the shorter
content followed by the tail of the longer, mid-line. qa-private-names' Env.WriteFile was
os.WriteFile, and the term list every work tree's pre-commit rewrites in the shared git directory
was left with a torn line that refused every commit (fedora-desktop#554).

Not caught: an in-place writer called by name at a shared path (the caller then knows the path,
and the rule cannot know who else reads it); a writer behind an interface method; flags the
function does not spell (a parameter).

How to fix: write a sibling created by os.CreateTemp in the target's directory and rename it over
the target, so a reader sees the old file or the new one, never a part; or create exclusively
(O_CREATE|O_EXCL) where the file must not exist yet.`,
	Run:        perPass(runWriterSeamInPlace),
	ResultType: noResultType,
	FactTypes:  []analysis.Fact{new(writesParamInPlaceFact)},
}

const writerSeamMsg = "%s writes the file it is given in place (truncate, then write), so a reader or a " +
	"second writer of the same file meets a part of it (project_writer_seam_in_place): hand on a writer " +
	"that writes a sibling and renames it over the file"

// oTrunc is O_TRUNC as Linux numbers it (os, syscall and unix alike).
const oTrunc = 0x200

// inPlaceCreates are the calls that write a file in place; a row with flags writes in place only
// when its flags hold O_TRUNC.
var inPlaceCreates = []tempCall{
	{"os", "", "WriteFile", 0, -1},
	{"os", "", "Create", 0, -1},
	{"os", "", "OpenFile", 0, 1},
	{"os", "Root", "WriteFile", 0, -1},
	{"os", "Root", "Create", 0, -1},
	{"os", "Root", "OpenFile", 0, 1},
	{unixPkg, "", "Open", 0, 1},
	{unixPkg, "", "Openat", 1, 2},
	{"syscall", "", "Open", 0, 1},
}

// writesParamInPlaceFact marks a function that writes the paths its parameters at Params name in
// place.
type writesParamInPlaceFact struct{ Params []int }

func (*writesParamInPlaceFact) AFact() {}

func (f *writesParamInPlaceFact) String() string {
	parts := make([]string, len(f.Params))
	for i, p := range f.Params {
		parts[i] = strconv.Itoa(p)
	}
	return fmt.Sprintf("writes its parameter %s in place", strings.Join(parts, ", "))
}

// seamPass is one package's judgement: its functions known to write a parameter's path in place.
type seamPass struct {
	pass  *analysis.Pass
	local map[*types.Func][]int
}

func runWriterSeamInPlace(pass *analysis.Pass) {
	s := &seamPass{pass: pass, local: map[*types.Func][]int{}}
	s.settle(funcDecls(pass))
	for fn, params := range s.local {
		pass.ExportObjectFact(fn, &writesParamInPlaceFact{Params: params})
	}
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			s.checkFile(f)
		}
	}
}

// settle finds the package's functions that write a parameter's path in place, to a fixed point
// (one can call another).
func (s *seamPass) settle(decls []*ast.FuncDecl) {
	for changed := true; changed; {
		changed = false
		for _, fd := range decls {
			fn, ok := s.pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			if params := s.writtenParams(fd.Type, fd.Body); len(params) > len(s.local[fn]) {
				s.local[fn], changed = params, true
			}
		}
	}
}

// writtenParams is the indexes of the parameters whose path body writes in place.
func (s *seamPass) writtenParams(ft *ast.FuncType, body *ast.BlockStmt) []int {
	keys := s.writes(body)
	var out []int
	i := 0
	for _, field := range ft.Params.List {
		for _, name := range field.Names {
			if keys[tempPathKey(s.pass, name)] {
				out = append(out, i)
			}
			i++
		}
		if len(field.Names) == 0 {
			i++
		}
	}
	return out
}

// writes is the path keys body writes in place (its nested function literals aside).
func (s *seamPass) writes(body *ast.BlockStmt) map[string]bool {
	keys := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			fn := calledFunc(s.pass, n)
			if c, found := matchTempCall(fn, inPlaceCreates); found {
				if c.path < len(n.Args) && s.truncates(body, c, n) {
					keys[tempPathKey(s.pass, n.Args[c.path])] = true
				}
				return true
			}
			for _, i := range s.paramsWritten(fn) {
				if i < len(n.Args) {
					keys[tempPathKey(s.pass, n.Args[i])] = true
				}
			}
		}
		return true
	})
	return keys
}

// truncates is whether the call c (a row of inPlaceCreates) truncates the file it opens.
func (s *seamPass) truncates(body *ast.BlockStmt, c tempCall, call *ast.CallExpr) bool {
	if c.flags < 0 {
		return true
	}
	return c.flags < len(call.Args) && holdsBit(s.pass, body, call.Args[c.flags], oTrunc)
}

// paramsWritten is the parameters fn writes in place, from this package's settling or another's
// fact.
func (s *seamPass) paramsWritten(fn *types.Func) []int {
	if fn == nil {
		return nil
	}
	if fn.Pkg() == s.pass.Pkg {
		return s.local[fn]
	}
	var fact writesParamInPlaceFact
	if s.pass.ImportObjectFact(fn, &fact) {
		return fact.Params
	}
	return nil
}

// checkFile reports each in-place writer f uses as a value.
func (s *seamPass) checkFile(f *ast.File) {
	called := map[ast.Node]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			switch fun := ast.Unparen(call.Fun).(type) {
			case *ast.SelectorExpr:
				called[fun.Sel] = true
			default:
				called[fun] = true
			}
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		if called[n] {
			return true
		}
		switch n := n.(type) {
		case *ast.Ident:
			if fn, ok := s.pass.TypesInfo.Uses[n].(*types.Func); ok && len(s.paramsWritten(fn)) > 0 {
				s.pass.Reportf(n.Pos(), writerSeamMsg, fn.Name())
			}
		case *ast.FuncLit:
			if len(s.writtenParams(n.Type, n.Body)) > 0 {
				s.pass.Reportf(n.Pos(), writerSeamMsg, "a function literal")
			}
		}
		return true
	})
}
