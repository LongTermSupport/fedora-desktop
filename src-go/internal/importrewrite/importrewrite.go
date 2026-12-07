// Package importrewrite is the go-import-rewrite command (Plan 00270 Tasks 2.3 and 2.5): it
// rewrites import paths across one Go module over go/ast, never by text substitution, when a tree
// moves to another module. Each mapping OLD=NEW rewrites the import OLD and every sub-package
// OLD/..., to NEW and NEW/...; the longest matching OLD wins. Aliases, blank and dot imports and
// comments are kept, and go/format prints the file, sorting each import group as gofmt does.
//
// The walk covers the module's .go files and leaves alone vendor/, testdata/, directories whose
// name starts with "." or "_", and any nested module (a directory with its own go.mod), as the go
// command does. Every file is parsed before any is written: one that does not parse, or a
// rewrite that would import one path twice under one name, fails the run with nothing written.
// --dry-run lists the files it would change and writes nothing.
//
// stdout is the payload, the changed (or, in a dry run, would-change) files relative to the root,
// one per line; diagnostics go to stderr. Exit 0 done, 1 a file failed, 64 bad usage.
package importrewrite

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Mapping is one import path prefix and what it becomes.
type Mapping struct {
	Old, New string
}

// ParseMapping reads OLD=NEW: two import paths, different, with no trailing slash, no quote and
// no whitespace.
func ParseMapping(s string) (Mapping, error) {
	old, repl, ok := strings.Cut(s, "=")
	if !ok {
		return Mapping{}, fmt.Errorf("mapping %q: want OLD=NEW", s)
	}
	for _, p := range []string{old, repl} {
		switch {
		case p == "":
			return Mapping{}, fmt.Errorf("mapping %q: an import path is empty", s)
		case strings.HasSuffix(p, "/") || strings.HasPrefix(p, "/"):
			return Mapping{}, fmt.Errorf("mapping %q: %q starts or ends with a slash", s, p)
		case strings.ContainsAny(p, "\"`= \t\r\n\\"):
			return Mapping{}, fmt.Errorf("mapping %q: %q is not an import path", s, p)
		}
	}
	if old == repl {
		return Mapping{}, fmt.Errorf("mapping %q: OLD and NEW are the same", s)
	}
	return Mapping{Old: old, New: repl}, nil
}

// rewritePath is the path the longest matching mapping gives, and whether one matched.
func rewritePath(p string, maps []Mapping) (string, bool) {
	var best Mapping
	found := false
	for _, m := range maps {
		if (p == m.Old || strings.HasPrefix(p, m.Old+"/")) && (!found || len(m.Old) > len(best.Old)) {
			best, found = m, true
		}
	}
	if !found {
		return "", false
	}
	return best.New + strings.TrimPrefix(p, best.Old), true
}

// App is the command: where its output goes.
type App struct {
	Stdout io.Writer
	Stderr io.Writer
}

const usageText = `usage: go-import-rewrite --root DIR --map OLD=NEW [--map OLD=NEW ...] [--skip DIR ...] [--dry-run]

Rewrite import paths across one Go module, over go/ast. Each --map rewrites the import OLD and
every sub-package OLD/... to NEW and NEW/...; the longest matching OLD wins. Aliases and comments
are kept and each file is printed by go/format. vendor/, testdata/, hidden directories and nested
modules are left alone, and so is each --skip directory. Every file is parsed first: one that
does not parse fails the run with nothing written.

  --root DIR      the module root (holds go.mod)
  --map OLD=NEW   an import path prefix and its replacement; repeatable
  --skip DIR      a directory of the module, from the root, left alone with all below it;
                  repeatable; it must exist
  --dry-run       list the files that would change, write nothing
  -h, --help      this text

stdout: the changed files, relative to the root. Exit 0 done, 1 a file failed, 64 bad usage.
`

type options struct {
	root   string
	maps   []Mapping
	skips  []string
	dryRun bool
	help   bool
}

// parseSkip reads a --skip value: a clean relative path inside the root, not the root itself.
func parseSkip(s string) (string, error) {
	if s == "" || filepath.IsAbs(s) || filepath.Clean(s) != s || s == "." || s == ".." || strings.HasPrefix(s, "../") {
		return "", fmt.Errorf("--skip %q: want a clean directory path inside the root, from the root", s)
	}
	return s, nil
}

// set takes the value of one flag that has one.
func (o *options) set(flag, value string) error {
	switch flag {
	case "--root":
		o.root = value
	case "--skip":
		skip, err := parseSkip(value)
		if err != nil {
			return err
		}
		o.skips = append(o.skips, skip)
	default:
		m, err := ParseMapping(value)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(o.maps, func(have Mapping) bool { return have.Old == m.Old }) {
			return fmt.Errorf("%s is mapped twice", m.Old)
		}
		o.maps = append(o.maps, m)
	}
	return nil
}

func parseArgs(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "-h", "--help":
			o.help = true
		case "--dry-run":
			o.dryRun = true
		case "--root", "--map", "--skip":
			if i+1 >= len(args) {
				return o, fmt.Errorf("%s needs a value", a)
			}
			i++
			if err := o.set(a, args[i]); err != nil {
				return o, err
			}
		default:
			return o, fmt.Errorf("unknown argument %q", a)
		}
	}
	if o.help {
		return o, nil
	}
	if o.root == "" {
		return o, errors.New("--root is required")
	}
	if len(o.maps) == 0 {
		return o, errors.New("at least one --map is required")
	}
	return o, nil
}

// Run rewrites the module and returns the exit status.
func (a App) Run(args []string) term.ExitCode {
	o, err := parseArgs(args)
	if err != nil {
		return a.usage(err)
	}
	if o.help {
		return a.print(a.Stdout, usageText, term.ExitOK)
	}
	if code, ok := a.checkPlaces(o); !ok {
		return code
	}
	files, err := goFiles(o.root, o.skips)
	if err != nil {
		return a.fail(err)
	}
	changes, err := rewriteAll(o.root, files, o.maps)
	if err != nil {
		return a.fail(err)
	}
	if len(changes) == 0 {
		return a.print(a.Stderr, "go-import-rewrite: no import in "+o.root+" matches a mapping; nothing to do\n", term.ExitOK)
	}
	if o.dryRun {
		if code := a.print(a.Stderr, fmt.Sprintf("go-import-rewrite: dry run, %d file(s) would change:\n", len(changes)), term.ExitOK); code != term.ExitOK {
			return code
		}
	}
	for _, c := range changes {
		if !o.dryRun {
			if err := fsx.WriteAtomic(filepath.Join(o.root, c.rel), "Go source", c.text, c.mode); err != nil {
				return a.fail(err)
			}
		}
		if code := a.print(a.Stdout, filepath.ToSlash(c.rel)+"\n", term.ExitOK); code != term.ExitOK {
			return code
		}
	}
	return term.ExitOK
}

// checkPlaces holds the root to a module root and each --skip to a directory under it; on a
// refusal it returns the exit status and false.
func (a App) checkPlaces(o options) (term.ExitCode, bool) {
	info, err := os.Stat(filepath.Join(o.root, "go.mod"))
	switch {
	case err != nil && fsx.Absent(err):
		return a.usage(fmt.Errorf("%s is not a module root (no go.mod file there)", o.root)), false
	case err != nil:
		return a.fail(fmt.Errorf("cannot look at %s/go.mod: %w", o.root, err)), false
	case !info.Mode().IsRegular():
		return a.usage(fmt.Errorf("%s is not a module root (its go.mod is not a regular file)", o.root)), false
	}
	for _, skip := range o.skips {
		info, err := os.Lstat(filepath.Join(o.root, skip))
		switch {
		case err != nil && fsx.Absent(err):
			return a.usage(fmt.Errorf("--skip %s: no such directory under %s", skip, o.root)), false
		case err != nil:
			return a.fail(fmt.Errorf("cannot look at %s/%s: %w", o.root, skip, err)), false
		case !info.IsDir():
			return a.usage(fmt.Errorf("--skip %s: not a directory", skip)), false
		}
	}
	return term.ExitOK, true
}

func (a App) print(w io.Writer, text string, code term.ExitCode) term.ExitCode {
	if _, err := io.WriteString(w, text); err != nil {
		return term.ExitFailure
	}
	return code
}

func (a App) usage(err error) term.ExitCode {
	if code := a.print(a.Stderr, "go-import-rewrite: "+err.Error()+"\n", term.ExitUsage); code != term.ExitUsage {
		return code
	}
	return a.print(a.Stderr, usageText, term.ExitUsage)
}

func (a App) fail(err error) term.ExitCode {
	return a.print(a.Stderr, "go-import-rewrite: "+err.Error()+"\n", term.ExitFailure)
}

// goFiles is every .go file of the module under root, relative to it, in walk order, outside
// the skipped directories.
func goFiles(root string, skips []string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			if slices.Contains(skips, rel) {
				return fs.SkipDir
			}
			return enterDir(root, p, d.Name())
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".go") {
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", root, err)
	}
	return files, nil
}

// enterDir is nil for a directory of the module, fs.SkipDir for one the go command leaves out.
func enterDir(root, p, name string) error {
	if p == root {
		return nil
	}
	if name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return fs.SkipDir
	}
	_, err := os.Lstat(filepath.Join(p, "go.mod"))
	switch {
	case err == nil:
		return fs.SkipDir
	case fsx.Absent(err):
		return nil
	default:
		return err
	}
}

type change struct {
	rel  string
	text []byte
	mode os.FileMode
}

// rewriteAll parses every file, then rewrites those with a matching import; any file that does
// not parse is an error before anything is returned for writing.
func rewriteAll(root string, files []string, maps []Mapping) ([]change, error) {
	fset := token.NewFileSet()
	parsed := make([]*ast.File, len(files))
	var bad []string
	for i, rel := range files {
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, parser.ParseComments)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		parsed[i] = f
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("%d file(s) do not parse, nothing written:\n  %s", len(bad), strings.Join(bad, "\n  "))
	}
	var out []change
	for i, f := range parsed {
		c, ok, err := rewriteFile(fset, f, filepath.Join(root, files[i]), maps)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", files[i], err)
		}
		if ok {
			c.rel = files[i]
			out = append(out, c)
		}
	}
	return out, nil
}

func rewriteFile(fset *token.FileSet, f *ast.File, abs string, maps []Mapping) (change, bool, error) {
	changed := false
	seen := map[string]bool{}
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return change{}, false, fmt.Errorf("import %s: %w", spec.Path.Value, err)
		}
		if repl, ok := rewritePath(p, maps); ok {
			spec.Path.Value = strconv.Quote(repl)
			p, changed = repl, true
		}
		key := p
		if spec.Name != nil {
			key = spec.Name.Name + " " + p
		}
		if seen[key] && (spec.Name == nil || spec.Name.Name != "_") {
			return change{}, false, fmt.Errorf("%s would be imported twice", p)
		}
		seen[key] = true
	}
	if !changed {
		return change{}, false, nil
	}
	info, err := os.Stat(abs)
	if err != nil {
		return change{}, false, err
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return change{}, false, fmt.Errorf("printing: %w", err)
	}
	return change{text: buf.Bytes(), mode: info.Mode().Perm()}, true, nil
}
