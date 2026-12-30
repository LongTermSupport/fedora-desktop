package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The fixture is a module "fix" split into the five groups. The defect is a kit leaf importing
// teamchat's clock (internal/stdinread and internal/leakcheck did, Plan 00270). Beside it: every
// import against the order kit ← teamchat ← ccy ← stays (a teamchat package importing ccy, by an
// alias and blank too; a ccy test importing a stays package; a kit external test importing
// stays), a moving package importing stays-v1, a sub-unit given its own group (installplay, a
// stays package inside teamchat's tree) found by the longest row, a known edge excused by its
// ratchet row and nothing else of its package, and a package with no group. Clean: imports down
// the order or inside a group, stays and stays-v1 importing anything, a package importing itself
// from its external test, the standard library, and the nested qa module, which is not judged.
func TestRepoBoundary(t *testing.T) {
	t.Parallel()
	groups := []repoUnit{
		{unit: "internal/kitleaf", group: groupKit},
		{unit: "internal/kitok", group: groupKit},
		{unit: "internal/known", group: groupKit},
		{unit: "internal/teamchat", group: groupTeamchat},
		{unit: "internal/teamchat/installplay", group: groupStays},
		{unit: "internal/ccytool", group: groupCcy},
		{unit: "internal/ccypub", group: groupCcy},
		{unit: "internal/ccyleaf", group: groupCcy},
		{unit: "cmd/tool", group: groupCcy},
		{unit: "internal/desktop", group: groupStays},
		{unit: "internal/bus", group: groupStaysV1},
	}
	known := []repoEdge{
		{from: "internal/known", to: "internal/teamchat/clock", task: "the fixture's known edge"},
	}
	// teamchat publishes its clock alone and ccy its ccypub alone: ccytool, desktop and installplay
	// import the clock (clean), desktop imports ccypub (clean), cmd/tool's import of
	// teamchat/member is flagged, and so is a package that stays importing ccytool, which is not
	// published; inside a group every package is open.
	api := []string{"internal/teamchat/clock", "internal/ccypub"}
	root := filepath.Join(analysistest.TestData(), "repoboundary")
	analysistest.Run(t, root, newRepoBoundary("fix", groups, api, known),
		"fix/internal/kitleaf",
		"fix/internal/kitok",
		"fix/internal/known",
		"fix/internal/teamchat/clock",
		"fix/internal/teamchat/member",
		"fix/internal/teamchat/installplay",
		"fix/internal/ccytool",
		"fix/internal/ccypub",
		"fix/internal/ccyleaf",
		"fix/cmd/tool",
		"fix/internal/desktop",
		"fix/internal/bus",
		"fix/internal/stray",
		"fix/qa/internal/gate",
	)
}

func TestRepoRel(t *testing.T) {
	cases := []struct {
		pkg, want string
		ok        bool
	}{
		{"m/internal/execx", "internal/execx", true},
		{"m/internal/execx_test", "internal/execx", true},
		{"m/internal/execx [m/internal/execx.test]", "internal/execx", true},
		{"m/internal/execx.test", "", false},
		{"m/qa/rules", "", false},
		{"m/qa", "", false},
		{"m", "", false},
		{"mx/internal/execx", "", false},
		{"golang.org/x/sys/unix", "", false},
	}
	for _, c := range cases {
		got, ok := repoRel("m", c.pkg)
		if got != c.want || ok != c.ok {
			t.Errorf("repoRel(m, %q) = %q, %v; want %q, %v", c.pkg, got, ok, c.want, c.ok)
		}
	}
}

// srcGoRoot is the src-go module's directory, two up from this package (src-go/qa/rules).
func srcGoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// Every group row names a package directory that exists, once: a package moved or removed
// takes its row with it.
func TestRepoGroupRowsExist(t *testing.T) {
	root := srcGoRoot(t)
	seen := map[string]bool{}
	for _, u := range repoGroups {
		if seen[u.unit] {
			t.Errorf("unit %s has two rows", u.unit)
		}
		seen[u.unit] = true
		info, err := os.Lstat(filepath.Join(root, u.unit))
		if err != nil || !info.IsDir() {
			t.Errorf("unit %s: no such package directory in src-go (%v)", u.unit, err)
		}
	}
}

// internal/hostgit stays with the desktop (issue #490): desktop commands import it, and the ccy
// repository has its own git seam, so a ccy row would send it to a repository that never reads it.
func TestHostgitStaysWithTheDesktop(t *testing.T) {
	if g, ok := groupOf(repoGroups, "internal/hostgit"); !ok || g != groupStays {
		t.Errorf("internal/hostgit is in group %v (found %v), want %v", g, ok, groupStays)
	}
}

// Every teamchatAPI row is a teamchat package directory, once, and says in its package doc that
// it is teamchat's published API.
func TestTeamchatAPIRowsArePublishedTeamchatPackages(t *testing.T) {
	checkAPIRows(t, teamchatAPI, groupTeamchat, "teamchat's published API")
}

// TestCcyAPIRowsArePublishedCcyPackages is the same for ccy's list (empty until a package is
// published with its reason), so the first entry added is checked.
func TestCcyAPIRowsArePublishedCcyPackages(t *testing.T) {
	checkAPIRows(t, ccyAPI, groupCcy, "ccy's published API")
}

// checkAPIRows holds that each entry of api is a package of group, listed once, whose package doc
// says mark: publishedAPI flattens the lists, so a package of another group in one would otherwise
// be accepted silently.
func checkAPIRows(t *testing.T, api []string, group repoGroup, mark string) {
	t.Helper()
	root := srcGoRoot(t)
	seen := map[string]bool{}
	for _, p := range api {
		if seen[p] {
			t.Errorf("%s is listed twice", p)
		}
		seen[p] = true
		if g, ok := groupOf(repoGroups, p); !ok || g != group {
			t.Errorf("%s is not a package of group %v (group %v)", p, group, g)
		}
		if !packageDocSays(t, filepath.Join(root, p), mark) {
			t.Errorf("%s: its package doc does not say %q", p, mark)
		}
	}
}

// packageDocSays is whether a package comment of a regular non-test .go file in dir holds mark,
// its lines joined.
func packageDocSays(t *testing.T, dir, mark string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if f.Doc != nil && strings.Contains(strings.Join(strings.Fields(f.Doc.Text()), " "), mark) {
			return true
		}
	}
	return false
}

// Every ratchet row is an edge the rule would report, and is still in the tree: an edge cut
// takes its row with it, so the ratchet only shrinks. Build tags are not applied, so an
// import in a tagged file counts.
func TestRepoBoundaryRatchetIsLive(t *testing.T) {
	root := srcGoRoot(t)
	for _, e := range repoBoundaryEdges {
		if e.task == "" {
			t.Errorf("edge %s -> %s needs the task that cuts it", e.from, e.to)
		}
		from, fromOK := groupOf(repoGroups, e.from)
		v, _ := repoRules{groups: repoGroups, api: publishedAPI()}.verdict(from, e.to)
		if !fromOK || v == importClean {
			t.Errorf("edge %s -> %s is not one the rule reports, so its row excuses nothing", e.from, e.to)
			continue
		}
		if !dirImports(t, filepath.Join(root, e.from), srcGoModule+"/"+e.to) {
			t.Errorf("edge %s -> %s is cut: no file of %s imports it; remove its row", e.from, e.to, e.from)
		}
	}
}

// dirImports is whether any regular .go file in dir imports path.
func dirImports(t *testing.T, dir, path string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, entry.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(f.Imports, func(s *ast.ImportSpec) bool {
			p, err := strconv.Unquote(s.Path.Value)
			return err == nil && p == path
		}) {
			return true
		}
	}
	return false
}
