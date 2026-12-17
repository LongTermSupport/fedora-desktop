package changed

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Issue #674: a file a Go test reads changes what that test proves, so a change to the file alone
// must run the test in diff mode. go-qa's diff mode runs a package for a changed Go file of its
// own or of a package it imports, for an embedded file, and for a file under its testdata; any
// other file it ignores (go-qa-ci internal/changed/packages.go, affectedBy). Every other reach is
// a row of scripts/qa-routing.tsv naming the package. The tests below find the reads a Go test
// really makes, not the paths it names: a call to a reading function whose path argument folds to
// a constant naming a file that exists. #670's name scan, which cannot tell a read from a sample,
// a prefix or a fake tree's entry, stays for what it judges (TestEveryFixtureAGoTestReadsIsRoutedToItsPackage).

// goReadFuncs are the standard calls that read a file by its path.
var goReadFuncs = map[string][]string{
	"os": {"ReadFile", "Open", "OpenFile"},
	"fs": {"ReadFile"},
}

// goRead is one read: the package (its directory, relative to src-go), the path as the source
// folds it, and where.
type goRead struct {
	pkg, path, at string
}

// goPkg is one package of either module, as the reads check needs it.
type goPkg struct {
	dir, importPath string
	imports         []string
	embeds          []string
	files           []*ast.File
}

// goModules maps a directory under src-go to the module path it belongs to: the nested qa module
// for qa/..., the main module for the rest.
func goImportPath(dir string) string {
	const mainModule = "github.com/LongTermSupport/fedora-desktop/src-go"
	if dir == "qa" || strings.HasPrefix(dir, "qa/") {
		return mainModule + "/" + dir
	}
	if dir == "." {
		return mainModule
	}
	return mainModule + "/" + dir
}

// scanGoPackages parses every Go file under srcGo (vendor and testdata trees, and directories Go
// ignores, left out) into its package.
func scanGoPackages(t *testing.T, srcGo string) (*token.FileSet, map[string]*goPkg) {
	t.Helper()
	fset := token.NewFileSet()
	pkgs := map[string]*goPkg{}
	tree := os.DirFS(srcGo)
	err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." && goIgnoredDir(d.Name()) {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, filepath.Join(srcGo, p), nil, parser.ParseComments)
		if err != nil {
			return err
		}
		dir := path.Dir(p)
		if pkgs[dir] == nil {
			pkgs[dir] = &goPkg{dir: dir, importPath: goImportPath(dir)}
		}
		pkgs[dir].add(f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fset, pkgs
}

// goIgnoredDir is a directory the Go tool does not build from, or this check leaves out.
func goIgnoredDir(name string) bool {
	return name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// add records a parsed file: its imports and its //go:embed patterns.
func (pkg *goPkg) add(f *ast.File) {
	pkg.files = append(pkg.files, f)
	for _, imp := range f.Imports {
		if v, err := strconv.Unquote(imp.Path.Value); err == nil {
			pkg.imports = append(pkg.imports, v)
		}
	}
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if rest, ok := strings.CutPrefix(c.Text, "//go:embed "); ok {
				pkg.embeds = append(pkg.embeds, strings.Fields(rest)...)
			}
		}
	}
}

// goReadsIn is each read in a package's files whose path folds to a constant.
func goReadsIn(fset *token.FileSet, pkg *goPkg) []goRead {
	consts := goStringConsts(pkg.files)
	readers := goReaderHelpers(pkg.files)
	var out []goRead
	for _, f := range pkg.files {
		// A read a test makes: production code reads at run time, from wherever it runs.
		if !strings.HasSuffix(fset.Position(f.Package).Filename, "_test.go") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if arg, isRead := goReadPathArg(call, readers); isRead {
				if p, folds := goFoldPath(arg, consts); folds {
					out = append(out, goRead{pkg: pkg.dir, path: p, at: fset.Position(call.Pos()).String()})
				}
			}
			return true
		})
	}
	return out
}

// goReadPathArg is the argument a read call takes its path from: the first of os's reads, the
// second of fs.ReadFile (after the file system), the path parameter of a package helper.
func goReadPathArg(call *ast.CallExpr, helpers map[string]int) (ast.Expr, bool) {
	at := -1
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		if x, ok := fn.X.(*ast.Ident); ok && slices.Contains(goReadFuncs[x.Name], fn.Sel.Name) {
			at = 0
			if x.Name == "fs" {
				at = 1
			}
		}
	case *ast.Ident:
		if i, ok := helpers[fn.Name]; ok {
			at = i
		}
	}
	if at < 0 || at >= len(call.Args) {
		return nil, false
	}
	return call.Args[at], true
}

// goReaderHelpers are the package's functions that read a file whose path is built from one of
// their parameters, directly or through another of them, with that parameter's index
// (readRepo(t, rel), which reads filepath.Join(repo, rel), is 1). A function that reads a path
// none of its parameters builds, or that two build, passes no path of its caller's to a read.
func goReaderHelpers(files []*ast.File) map[string]int {
	helpers := map[string]int{}
	for changed := true; changed; {
		changed = false
		for _, f := range files {
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Body == nil {
					continue
				}
				if _, known := helpers[fn.Name.Name]; known {
					continue
				}
				if i, reads := goHelperPathParam(fn, helpers); reads {
					helpers[fn.Name.Name] = i
					changed = true
				}
			}
		}
	}
	return helpers
}

// goHelperPathParam is the index of the one parameter a read in the function builds its path from.
func goHelperPathParam(fn *ast.FuncDecl, helpers map[string]int) (int, bool) {
	params := map[string]int{}
	i := 0
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			params[name.Name] = i
			i++
		}
		if len(field.Names) == 0 {
			i++
		}
	}
	found, ok := -1, false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall || ok {
			return !ok
		}
		arg, isRead := goReadPathArg(call, helpers)
		if !isRead {
			return true
		}
		var used []int
		ast.Inspect(arg, func(m ast.Node) bool {
			if id, isIdent := m.(*ast.Ident); isIdent {
				if p, isParam := params[id.Name]; isParam && !slices.Contains(used, p) {
					used = append(used, p)
				}
			}
			return true
		})
		if len(used) == 1 {
			found, ok = used[0], true
		}
		return true
	})
	return found, ok
}

// goStringConsts are the package's string constants that fold, a name with two values dropped.
func goStringConsts(files []*ast.File) map[string]string {
	specs := goConstSpecs(files)
	consts := map[string]string{}
	for range specs {
		for name, values := range specs {
			if _, done := consts[name]; done || len(values) != 1 {
				continue
			}
			if v, ok := goFoldPath(values[0], consts); ok {
				consts[name] = v
			}
		}
	}
	return consts
}

// goConstSpecs is every constant's value expressions, by name, across the files.
func goConstSpecs(files []*ast.File) map[string][]ast.Expr {
	specs := map[string][]ast.Expr{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			vs, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, name := range vs.Names {
				if i < len(vs.Values) && name.Obj != nil && name.Obj.Kind == ast.Con {
					specs[name.Name] = append(specs[name.Name], vs.Values[i])
				}
			}
			return true
		})
	}
	return specs
}

// goFoldPath is the path an expression builds from constants: a string literal, a constant, a
// sum of them, or a filepath.Join or path.Join whose arguments after its leading variables (a
// root, as in Join(repo, "scripts", "x")) are all constants.
func goFoldPath(e ast.Expr, consts map[string]string) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.Ident:
		v, ok := consts[x.Name]
		return v, ok
	case *ast.ParenExpr:
		return goFoldPath(x.X, consts)
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		a, okA := goFoldPath(x.X, consts)
		b, okB := goFoldPath(x.Y, consts)
		return a + b, okA && okB
	case *ast.CallExpr:
		if !goIsJoin(x) {
			return "", false
		}
		var parts []string
		for _, a := range x.Args {
			v, ok := goFoldPath(a, consts)
			switch {
			case ok:
				parts = append(parts, v)
			case len(parts) > 0:
				return "", false
			}
		}
		return path.Join(parts...), len(parts) > 0
	}
	return "", false
}

// goIsJoin is whether the call is filepath.Join or path.Join.
func goIsJoin(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Join" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && (pkg.Name == "filepath" || pkg.Name == "path")
}

// goReadFile is the repository file a read names, relative to the repository root: the path from
// the package's directory, or from the root (a Join whose leading root is a variable), whichever
// is a regular file there. A path to no regular file is no read this check judges.
func goReadFile(root string, r goRead) (string, bool) {
	if path.IsAbs(r.path) || r.path == "" {
		return "", false
	}
	fromPkg := path.Join("src-go", r.pkg, r.path)
	fromRoot := path.Clean(r.path)
	for strings.HasPrefix(fromRoot, "../") {
		fromRoot = strings.TrimPrefix(fromRoot, "../")
	}
	for _, c := range []string{fromPkg, fromRoot} {
		if c == ".." || strings.HasPrefix(c, "../") {
			continue
		}
		if st, err := os.Stat(filepath.Join(root, c)); err == nil && st.Mode().IsRegular() {
			return c, true
		}
	}
	return "", false
}

// goImporters is, for each package directory, every package directory that imports it, directly
// or not, itself included.
func goImporters(pkgs map[string]*goPkg) map[string]map[string]bool {
	byImport := map[string]string{}
	for dir, p := range pkgs {
		byImport[p.importPath] = dir
	}
	direct := map[string][]string{}
	for dir, p := range pkgs {
		for _, imp := range p.imports {
			if target, ok := byImport[imp]; ok {
				direct[target] = append(direct[target], dir)
			}
		}
	}
	out := map[string]map[string]bool{}
	for dir := range pkgs {
		seen := map[string]bool{dir: true}
		queue := []string{dir}
		for len(queue) > 0 {
			next := queue[0]
			queue = queue[1:]
			for _, imp := range direct[next] {
				if !seen[imp] {
					seen[imp] = true
					queue = append(queue, imp)
				}
			}
		}
		out[dir] = seen
	}
	return out
}

// goDiffModeRuns is whether go-qa's diff mode, given a change to file alone, runs pkg on its own:
// file is Go source of a package pkg is or imports, embedded by one, or under pkg's testdata.
func goDiffModeRuns(file, pkg string, pkgs map[string]*goPkg, importers map[string]map[string]bool) bool {
	rel, inSrcGo := strings.CutPrefix(file, "src-go/")
	if !inSrcGo {
		return false
	}
	dir := path.Dir(rel)
	if strings.HasSuffix(rel, ".go") && !strings.Contains("/"+dir+"/", "/testdata/") {
		return importers[dir][pkg]
	}
	for owner, p := range pkgs {
		sub, under := strings.CutPrefix(rel, owner+"/")
		if owner == "." {
			sub, under = rel, true
		}
		if !under {
			continue
		}
		if strings.HasPrefix(sub, "testdata/") && owner == pkg {
			return true
		}
		if slices.ContainsFunc(p.embeds, func(pat string) bool { return goEmbedMatches(pat, sub) }) && importers[owner][pkg] {
			return true
		}
	}
	return false
}

// goEmbedMatches is whether a //go:embed pattern names the file (a glob, or a directory above it).
func goEmbedMatches(pattern, file string) bool {
	pattern = strings.TrimPrefix(pattern, "all:")
	if ok, err := path.Match(pattern, file); err == nil && ok {
		return true
	}
	return strings.HasPrefix(file, strings.TrimSuffix(pattern, "/")+"/")
}

// goRowRuns is whether the go check a plan holds runs pkg: the whole gate, or a named package
// that pkg is, or imports (go-qa's --also-packages runs the named packages and their importers).
func goRowRuns(p *plan, pkg string, importers map[string]map[string]bool) bool {
	if p.checks["go"] == nil {
		return false
	}
	if len(p.goFull) > 0 {
		return true
	}
	return slices.ContainsFunc(p.goPackages, func(named string) bool {
		if tree, isTree := strings.CutSuffix(named, "/..."); isTree {
			for dir, users := range importers {
				if (dir == tree || strings.HasPrefix(dir, tree+"/")) && users[pkg] {
					return true
				}
			}
			return false
		}
		return importers[named][pkg]
	})
}

// A file a Go test reads is reached by a change to it alone: go-qa's diff mode runs the reading
// package for its own reasons, or a row of scripts/qa-routing.tsv names the package (issue #674).
func TestEveryFileAGoTestReadsRunsThatTestWhenItChanges(t *testing.T) {
	s := realSession(t)
	fset, pkgs := scanGoPackages(t, filepath.Join(s.root, "src-go"))
	importers := goImporters(pkgs)
	kept := s.plan
	defer func() { s.plan = kept }()
	reads := goRepoReads(s.root, fset, pkgs)
	if len(reads) == 0 {
		t.Fatal("no Go test read was found: the scan has stopped seeing reads")
	}
	for _, r := range reads {
		if goDiffModeRuns(r.path, r.pkg, pkgs, importers) {
			continue
		}
		s.plan = &plan{checks: map[string]*checkPlan{}, covered: map[string]bool{}}
		if err := s.classify(context.Background(), collected{existing: []string{r.path}}); err != nil {
			t.Fatal(err)
		}
		if !goRowRuns(s.plan, r.pkg, importers) {
			t.Errorf("%s: package %s reads %s, but a change to that file alone runs none of its tests in diff mode: add the package to a go row of scripts/qa-routing.tsv that matches the file", r.at, r.pkg, r.path)
		}
	}
	t.Logf("%d files read by Go tests, each judged", len(reads))
}

// goRepoReads is each distinct (package, repository file) read, its path resolved from the root,
// in package order.
func goRepoReads(root string, fset *token.FileSet, pkgs map[string]*goPkg) []goRead {
	seen := map[goRead]bool{}
	var out []goRead
	for _, dir := range slices.Sorted(maps.Keys(pkgs)) {
		for _, r := range goReadsIn(fset, pkgs[dir]) {
			file, ok := goReadFile(root, r)
			key := goRead{pkg: r.pkg, path: file}
			if !ok || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, goRead{pkg: r.pkg, path: file, at: r.at})
		}
	}
	return out
}

func goParse(t *testing.T, src string) (*token.FileSet, *goPkg) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x_test.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	return fset, &goPkg{dir: "internal/x", files: []*ast.File{f}}
}

func TestTheReadsScanFindsReadsAndNotNames(t *testing.T) {
	fset, pkg := goParse(t, `package x
const pin = "files/usr/local/share/x.pin"
const sample = "files/sample.txt"
var repo = "../../.."
func readRepo(t *testing.T, rel string) []byte { b, _ := os.ReadFile(filepath.Join(repo, rel)); return b }
func loadPin(t *testing.T) []byte { return readRepo(t, pin) }
func assertCheck(t *testing.T, check, file string) { os.ReadFile("routing.tsv"); _ = file }
func TestA(t *testing.T) {
	assertCheck(t, "walk-open", "helpers/a.py")
	fs.ReadFile(tree, "scripts/fake.tsv")
	os.ReadFile("../../../scripts/a.tsv")
	os.Open(filepath.Join("..", "..", "..", "tests", "fixtures", "b"))
	readRepo(t, "src-go/internal/y/defaults.json")
	_ = strings.HasPrefix(sample, "files/")
	os.ReadFile(filepath.Join(dir, name))
	os.ReadFile(filepath.Join("..", name))
}`)
	var got []string
	for _, r := range goReadsIn(fset, pkg) {
		got = append(got, r.path)
	}
	want := []string{"files/usr/local/share/x.pin", "routing.tsv", "scripts/fake.tsv", "../../../scripts/a.tsv", "../../../tests/fixtures/b", "src-go/internal/y/defaults.json"}
	if !slices.Equal(got, want) {
		t.Fatalf("reads %q, want %q (a named sample, a path ending in a variable and an argument no read is built from are no reads)", got, want)
	}
	prodSet := token.NewFileSet()
	f, err := parser.ParseFile(prodSet, "app.go", `package x
func load() { os.ReadFile("vars/fedora-version.yml") }`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := goReadsIn(prodSet, &goPkg{dir: "internal/x", files: []*ast.File{f}}); len(got) != 0 {
		t.Fatalf("a read in production code is no test's read, got %v", got)
	}
}

func TestDiffModeRunsAReaderOnlyForItsOwnGoReachableFiles(t *testing.T) {
	pkgs := map[string]*goPkg{
		"internal/a": {dir: "internal/a", importPath: goImportPath("internal/a"), embeds: []string{"data.json", "tmpl"}},
		"internal/b": {dir: "internal/b", importPath: goImportPath("internal/b"), imports: []string{goImportPath("internal/a")}},
		"internal/c": {dir: "internal/c", importPath: goImportPath("internal/c"), imports: []string{goImportPath("internal/b")}},
		"internal/d": {dir: "internal/d", importPath: goImportPath("internal/d")},
	}
	imp := goImporters(pkgs)
	for _, tc := range []struct {
		file, pkg string
		want      bool
	}{
		{"src-go/internal/a/data.json", "internal/c", true},   // embedded; c imports a through b
		{"src-go/internal/a/tmpl/x.txt", "internal/a", true},  // under an embedded directory
		{"src-go/internal/a/data.json", "internal/d", false},  // d does not import a
		{"src-go/internal/a/other.json", "internal/a", false}, // neither embedded nor testdata: ignored
		{"src-go/internal/a/testdata/f", "internal/a", true},  // its own testdata
		{"src-go/internal/a/testdata/f", "internal/b", false}, // another package's testdata
		{"src-go/internal/a/a.go", "internal/c", true},        // Go source of a package it imports
		{"scripts/qa-routing.tsv", "internal/a", false},       // outside src-go
	} {
		if got := goDiffModeRuns(tc.file, tc.pkg, pkgs, imp); got != tc.want {
			t.Errorf("diff mode runs %s for %s = %v, want %v", tc.pkg, tc.file, got, tc.want)
		}
	}
}

func TestARowRunsTheNamedPackagesAndTheirImporters(t *testing.T) {
	pkgs := map[string]*goPkg{
		"internal/a":   {dir: "internal/a", importPath: goImportPath("internal/a")},
		"internal/b":   {dir: "internal/b", importPath: goImportPath("internal/b"), imports: []string{goImportPath("internal/a")}},
		"internal/c":   {dir: "internal/c", importPath: goImportPath("internal/c")},
		"internal/t/u": {dir: "internal/t/u", importPath: goImportPath("internal/t/u")},
	}
	imp := goImporters(pkgs)
	p := &plan{checks: map[string]*checkPlan{"go": {}}, goPackages: []string{"internal/a", "internal/t/..."}}
	if !goRowRuns(p, "internal/b", imp) || !goRowRuns(p, "internal/t/u", imp) || goRowRuns(p, "internal/c", imp) {
		t.Fatal("a row runs its named packages, their importers and the packages of a named tree, and no other")
	}
	if goRowRuns(&plan{checks: map[string]*checkPlan{}, goPackages: []string{"internal/c"}}, "internal/c", imp) {
		t.Fatal("a plan with no go check runs no package")
	}
}
