package rules

import (
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// project_repo_boundary judges the packages as the default build sees them, so a file behind a
// build tag is not judged: a package that stays could import a package that leaves from a tagged
// file and the rule would say nothing (issue #689). Today no first-party file under src-go has a
// build constraint that imports a package of this module; this test turns that "today" into a
// rule. When a tagged file first needs a module import, it fails, and its author chooses: run
// the rule over that tag too, or keep the import out of the tagged file.

// taggedModuleImports lists the files of fsys (src-go) with a build constraint that import a
// package of module, sorted as the walk finds them. The vendored trees, the testdata trees and
// the nested qa module (judged by its own rules) are not first-party code of this module.
func taggedModuleImports(fsys fs.FS, module string) ([]string, error) {
	var found []string
	fset := token.NewFileSet()
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && (d.Name() == "vendor" || d.Name() == "testdata" || p == "qa") {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || path.Ext(p) != ".go" {
			return nil
		}
		hit, err := taggedImporter(fsys, fset, module, p)
		if hit {
			found = append(found, p)
		}
		return err
	})
	return found, err
}

// taggedImporter is whether the file p is outside a default build by a constraint, in a line or
// in its name, and imports a package of module.
func taggedImporter(fsys fs.FS, fset *token.FileSet, module, p string) (bool, error) {
	src, err := fs.ReadFile(fsys, p)
	if err != nil {
		return false, err
	}
	f, err := parser.ParseFile(fset, p, src, parser.ImportsOnly|parser.ParseComments)
	if err != nil || !importsModule(f, module) {
		return false, err
	}
	named, err := nameConstrained(fsys, p)
	return err == nil && (hasBuildConstraint(f) || named), err
}

// nameConstrained is whether the file's name carries a GOOS or GOARCH constraint (a_windows.go,
// b_arm64_test.go), which excludes it from a build on another system with no //go:build line.
// go/build knows the names: under a system and an architecture nothing is called, a file with such
// a name is out and one without is in.
func nameConstrained(fsys fs.FS, p string) (bool, error) {
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH = "nowhere", "nowhere"
	ctx.OpenFile = func(name string) (io.ReadCloser, error) { return fsys.Open(name) }
	ok, err := ctx.MatchFile(path.Dir(p), path.Base(p))
	if err != nil {
		return false, err
	}
	// A //go:build line reads as out too; the caller counts those itself, and either way the file
	// is one the default build may not see.
	return !ok, nil
}

// hasBuildConstraint is whether a comment above the package clause is a //go:build or // +build
// line: a constraint is read only there, so prose in a package doc that says so is not one.
func hasBuildConstraint(f *ast.File) bool {
	for _, group := range f.Comments {
		if group.Pos() >= f.Package {
			return false
		}
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
				return true
			}
		}
	}
	return false
}

// importsModule is whether the file imports a package of module.
func importsModule(f *ast.File, module string) bool {
	return slices.ContainsFunc(f.Imports, func(s *ast.ImportSpec) bool {
		p, err := strconv.Unquote(s.Path.Value)
		return err == nil && (p == module || strings.HasPrefix(p, module+"/"))
	})
}

func TestATaggedFileImportingTheModuleIsFound(t *testing.T) {
	const module = "m/src-go"
	fsys := fstest.MapFS{
		"internal/a/a.go":             {Data: []byte("package a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/a_linux.go":       {Data: []byte("//go:build linux\n\npackage a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/a_old.go":         {Data: []byte("// +build linux\n\npackage a\n\nimport b \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/a_std.go":         {Data: []byte("//go:build linux\n\npackage a\n\nimport \"os\"\n\nvar _ = os.Args\n")},
		"internal/a/a_other.go":       {Data: []byte("//go:build linux\n\npackage a\n\nimport \"example.com/other/b\"\n\nvar _ = b.X\n")},
		"internal/a/a_windows.go":     {Data: []byte("package a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/b_arm64_test.go":  {Data: []byte("package a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/c_linux_amd64.go": {Data: []byte("package a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/linux.go":         {Data: []byte("package a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/a_root.go":        {Data: []byte("//go:build linux\n\npackage a\n\nimport \"m/src-go\"\n\nvar _ = root.X\n")},
		"internal/a/a_doc.go":         {Data: []byte("// Package a says //go:build in prose.\npackage a\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"vendor/v/v.go":               {Data: []byte("//go:build linux\n\npackage v\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"internal/a/testdata/t.go":    {Data: []byte("//go:build linux\n\npackage t\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
		"qa/q/q.go":                   {Data: []byte("//go:build linux\n\npackage q\n\nimport \"m/src-go/internal/b\"\n\nvar _ = b.X\n")},
	}
	got, err := taggedModuleImports(fsys, module)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"internal/a/a_linux.go", "internal/a/a_old.go", "internal/a/a_root.go", "internal/a/a_windows.go",
		"internal/a/b_arm64_test.go", "internal/a/c_linux_amd64.go",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("tagged files importing the module = %v, want %v", got, want)
	}
}

func TestNoFirstPartyTaggedFileImportsThisModule(t *testing.T) {
	got, err := taggedModuleImports(os.DirFS(srcGoRoot(t)), srcGoModule)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Errorf("project_repo_boundary does not judge a file behind a build tag, and these import a package of this module: %v; "+
			"run the rule over their tag as well, or keep the import out of them (issue #689)", got)
	}
}
