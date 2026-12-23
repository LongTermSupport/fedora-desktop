package importrewrite

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	clockMap = "example.com/app/internal/clock=github.com/LongTermSupport/lts-agentic-go-kit/clock"
	uiMap    = "example.com/app/internal/ui=github.com/LongTermSupport/lts-agentic-go-kit/ui"
)

func TestParseMapping(t *testing.T) {
	m, err := ParseMapping("a.com/x/internal/clock=b.com/kit/clock")
	if err != nil || m != (Mapping{Old: "a.com/x/internal/clock", New: "b.com/kit/clock"}) {
		t.Fatalf("got %+v, %v", m, err)
	}
	for _, bad := range []string{"", "a.com/x", "=b.com/y", "a.com/x=", "a.com/x=a.com/x", "a.com/x/=b.com/y", "a.com/x=b.com/y/", `a.com/"x=b.com/y`, "a.com/x=b.com/y=z", "a.com/ x=b.com/y"} {
		if m, err := ParseMapping(bad); err == nil {
			t.Errorf("%q parsed as %+v", bad, m)
		}
	}
}

func TestRewritePathMatchesAPrefixAndItsSubPackagesOnly(t *testing.T) {
	maps := []Mapping{
		{Old: "a.com/x/internal/ui", New: "b.com/kit/ui"},
		{Old: "a.com/x/internal/ui/frame", New: "b.com/frame"},
	}
	for in, want := range map[string]string{
		"a.com/x/internal/ui":           "b.com/kit/ui",
		"a.com/x/internal/ui/list":      "b.com/kit/ui/list",
		"a.com/x/internal/ui/frame":     "b.com/frame",
		"a.com/x/internal/ui/frame/sub": "b.com/frame/sub",
		"a.com/x/internal/uikit":        "",
		"fmt":                           "",
	} {
		got, ok := rewritePath(in, maps)
		if want == "" {
			if ok {
				t.Errorf("%s rewritten to %s", in, got)
			}
			continue
		}
		if !ok || got != want {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
}

// copyTree copies the fixture module into a scratch directory.
func copyTree(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	src := os.DirFS(from)
	err := fs.WalkDir(src, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o750)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("fixture %s is not a regular file", rel)
		}
		body, err := fs.ReadFile(src, rel)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), body, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return to
}

func write(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

type result struct {
	code        term.ExitCode
	out, errOut string
}

func run(args ...string) result {
	var out, errOut bytes.Buffer
	code := App{Stdout: &out, Stderr: &errOut}.Run(args)
	return result{code: code, out: out.String(), errOut: errOut.String()}
}

// fixture is the module under testdata, copied, with the trees the walk must leave alone added:
// vendor/, testdata/ (holding a file that does not parse), a hidden directory and a nested module.
func fixture(t *testing.T) string {
	t.Helper()
	root := copyTree(t, filepath.Join("testdata", "module", "in"))
	leftAlone := "package x\n\nimport \"example.com/app/internal/clock\"\n\nvar _ = clock.Now\n"
	write(t, root, "vendor/example.com/dep/dep.go", leftAlone)
	write(t, root, "testdata/broken.go", "package broken\n\nfunc {\n")
	write(t, root, ".hidden/h.go", leftAlone)
	write(t, root, "nested/go.mod", "module example.com/nested\n")
	write(t, root, "nested/n.go", leftAlone)
	return root
}

func TestRewritesTheModuleToTheGoldenFiles(t *testing.T) {
	root := fixture(t)
	r := run("--root", root, "--map", clockMap, "--map", uiMap)
	if r.code != term.ExitOK {
		t.Fatalf("exit %d, stderr %s", r.code, r.errOut)
	}
	want := filepath.Join("testdata", "module", "want")
	for _, rel := range []string{"app.go", "sub/pkg/single_test.go"} {
		if got, exp := read(t, filepath.Join(root, rel)), read(t, filepath.Join(want, rel)); got != exp {
			t.Errorf("%s:\n--- got\n%s\n--- want\n%s", rel, got, exp)
		}
	}
	if got := strings.Fields(r.out); !slices.Equal(got, []string{"app.go", "sub/pkg/single_test.go"}) {
		t.Errorf("stdout lists %v", got)
	}
	if got, exp := read(t, filepath.Join(root, "untouched.go")), read(t, filepath.Join("testdata", "module", "in", "untouched.go")); got != exp {
		t.Errorf("a file no mapping names changed:\n%s", got)
	}
	for _, rel := range []string{"vendor/example.com/dep/dep.go", ".hidden/h.go", "nested/n.go"} {
		if strings.Contains(read(t, filepath.Join(root, rel)), "lts-agentic-go-kit") {
			t.Errorf("%s was rewritten", rel)
		}
	}
}

func TestDryRunListsTheFilesAndWritesNothing(t *testing.T) {
	root := fixture(t)
	before := read(t, filepath.Join(root, "app.go"))
	r := run("--root", root, "--map", clockMap, "--dry-run")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d, stderr %s", r.code, r.errOut)
	}
	if got := strings.Fields(r.out); !slices.Equal(got, []string{"app.go", "sub/pkg/single_test.go"}) {
		t.Errorf("stdout lists %v", got)
	}
	if !strings.Contains(r.errOut, "dry run") {
		t.Errorf("stderr does not say it is a dry run: %s", r.errOut)
	}
	if read(t, filepath.Join(root, "app.go")) != before {
		t.Error("a dry run wrote app.go")
	}
}

// A file that does not parse stops the run before any file is written: a half-rewritten tree is
// worse than none.
func TestAFileThatDoesNotParseFailsAndWritesNothing(t *testing.T) {
	root := fixture(t)
	write(t, root, "zz_broken.go", "package app\n\nimport (\n")
	before := read(t, filepath.Join(root, "app.go"))
	r := run("--root", root, "--map", clockMap)
	if r.code != term.ExitFailure || !strings.Contains(r.errOut, "zz_broken.go") || r.out != "" {
		t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.out, r.errOut)
	}
	if read(t, filepath.Join(root, "app.go")) != before {
		t.Error("app.go was written although another file does not parse")
	}
}

// Two imports that become one path under one name do not compile, so the run refuses them.
func TestTwoImportsMappedToOnePathFail(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/app\n")
	write(t, root, "a.go", "package app\n\nimport (\n\t\"example.com/app/internal/clock\"\n\t\"example.com/kit/clock\"\n)\n\nvar _, _ = clock.A, clock.B\n")
	r := run("--root", root, "--map", "example.com/app/internal/clock=example.com/kit/clock")
	if r.code != term.ExitFailure || !strings.Contains(r.errOut, "imported twice") {
		t.Fatalf("exit %d, stderr %s", r.code, r.errOut)
	}
}

// --skip leaves a directory of the module and everything below it alone, as a tree frozen in
// place must be (Plan 00270 Task 2.5: the old kit trees keep their imports until deleted).
func TestSkipLeavesADirectoryAlone(t *testing.T) {
	root := fixture(t)
	before := read(t, filepath.Join(root, "sub", "pkg", "single_test.go"))
	r := run("--root", root, "--map", clockMap, "--map", uiMap, "--skip", "sub")
	if r.code != term.ExitOK {
		t.Fatalf("exit %d, stderr %s", r.code, r.errOut)
	}
	if got := strings.Fields(r.out); !slices.Equal(got, []string{"app.go"}) {
		t.Errorf("stdout lists %v", got)
	}
	if read(t, filepath.Join(root, "sub", "pkg", "single_test.go")) != before {
		t.Error("a file under a skipped directory was rewritten")
	}
}

func TestNothingToRewriteSaysSo(t *testing.T) {
	root := fixture(t)
	r := run("--root", root, "--map", "example.com/none=example.com/other")
	if r.code != term.ExitOK || r.out != "" || !strings.Contains(r.errOut, "no import") {
		t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.out, r.errOut)
	}
}

func TestUsageErrors(t *testing.T) {
	root := fixture(t)
	for name, args := range map[string][]string{
		"no root":         {"--map", clockMap},
		"no map":          {"--root", root},
		"bad map":         {"--root", root, "--map", "nonsense"},
		"duplicate old":   {"--root", root, "--map", clockMap, "--map", "example.com/app/internal/clock=example.com/x"},
		"unknown flag":    {"--root", root, "--map", clockMap, "--nope"},
		"dangling root":   {"--root"},
		"dangling map":    {"--root", root, "--map"},
		"root not module": {"--root", filepath.Join(root, "sub"), "--map", clockMap},
		"root missing":    {"--root", filepath.Join(root, "absent"), "--map", clockMap},
		"dangling skip":   {"--root", root, "--map", clockMap, "--skip"},
		"skip absolute":   {"--root", root, "--map", clockMap, "--skip", "/sub"},
		"skip outside":    {"--root", root, "--map", clockMap, "--skip", "../sub"},
		"skip unclean":    {"--root", root, "--map", clockMap, "--skip", "sub/"},
		"skip root":       {"--root", root, "--map", clockMap, "--skip", "."},
		"skip missing":    {"--root", root, "--map", clockMap, "--skip", "absent"},
		"skip a file":     {"--root", root, "--map", clockMap, "--skip", "app.go"},
	} {
		if r := run(args...); r.code != term.ExitUsage || r.errOut == "" {
			t.Errorf("%s: exit %d, want %d; stderr %q", name, r.code, term.ExitUsage, r.errOut)
		}
	}
	if r := run("--help"); r.code != term.ExitOK || !strings.Contains(r.out, "usage: go-import-rewrite") {
		t.Errorf("--help: exit %d, %s", r.code, r.out)
	}
}
