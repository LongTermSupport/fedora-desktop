package extractedtrees

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseReadsRowsAndSkipsCommentsAndBlankLines(t *testing.T) {
	text := "# header\n\nsrc-go/internal/clock\tgithub.com/example/kit\n# more\nsrc-go/internal/bus/\tgithub.com/example/bus\n"
	rows, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{{Tree: "src-go/internal/clock", Repository: "github.com/example/kit", Line: 3}, {Tree: "src-go/internal/bus", Repository: "github.com/example/bus", Line: 5}}
	if !slices.Equal(rows, want) {
		t.Fatalf("rows %+v, want %+v", rows, want)
	}
}

func TestParseOfAHeaderOnlyTableIsNoRows(t *testing.T) {
	rows, err := Parse("# only a header\n#   tree\trepository\n")
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows %v, err %v", rows, err)
	}
}

func TestParseRefusesABadRowNamingItsLine(t *testing.T) {
	for name, text := range map[string]string{
		"one column":       "src-go/internal/clock\n",
		"three columns":    "src-go/internal/clock\tgithub.com/example/kit\textra\n",
		"empty tree":       "\tgithub.com/example/kit\n",
		"empty repository": "src-go/internal/clock\t\n",
		"absolute tree":    "/src-go/internal/clock\tgithub.com/example/kit\n",
		"tree escapes":     "../other\tgithub.com/example/kit\n",
		"unclean tree":     "src-go//internal/./clock\tgithub.com/example/kit\n",
		"root as tree":     ".\tgithub.com/example/kit\n",
		"space in repo":    "src-go/internal/clock\tgithub.com/example kit\n",
		"duplicate":        "# h\nsrc-go/internal/clock\ta/b\nsrc-go/internal/clock/\tc/d\n",
		"star in tree":     "src-go/internal/*\tgithub.com/example/kit\n",
		"question in tree": "src-go/internal/cloc?\tgithub.com/example/kit\n",
		"class in tree":    "src-go/internal/[a-c]lock\tgithub.com/example/kit\n",
		"braces in tree":   "src-go/internal/{clock,bus}\tgithub.com/example/kit\n",
		"space in tree":    "src-go/internal/clock \tgithub.com/example/kit\n",
		"backslash":        "src-go\\internal\tgithub.com/example/kit\n",
	} {
		_, err := Parse(text)
		if err == nil {
			t.Errorf("%s: parsed without error", name)
			continue
		}
		if !strings.Contains(err.Error(), "line ") {
			t.Errorf("%s: error names no line: %v", name, err)
		}
	}
}

func TestTouchedNamesFilesUnderATreeAndNothingBesideIt(t *testing.T) {
	rows := []Row{{Tree: "src-go/internal/clock", Repository: "github.com/example/kit", Line: 2}}
	files := []string{
		"src-go/internal/clock/clock.go",
		"src-go/internal/clock/sub/x.go",
		"src-go/internal/clock",
		"src-go/internal/clockwork/x.go",
		"docs/clock.md",
	}
	got := Touched(rows, files)
	want := []Finding{
		{File: "src-go/internal/clock/clock.go", Row: rows[0]},
		{File: "src-go/internal/clock/sub/x.go", Row: rows[0]},
		{File: "src-go/internal/clock", Row: rows[0]},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("findings %+v, want %+v", got, want)
	}
}

// The table the repository ships parses. Its rows are whatever trees are frozen now, so no test
// may depend on how many it holds.
func TestTheShippedTableParses(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", TablePath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(string(body)); err != nil {
		t.Fatal(err)
	}
}

// handovers are the trees listed as moved whose copy is still in this checkout, because their last
// readers here are still moving (Plan 00270). The list only shrinks: a tree leaves it in the
// commit that deletes the tree, and the test holds that. That no name is added is held by review:
// a name added here freezes a live tree, which is the owner's decision.
var handovers = []string{
	"src-go/cmd/agent-bus-lightning",
	"src-go/cmd/ccy-start-claude",
	"src-go/cmd/container-images",
	"src-go/cmd/teamchat-lightning",
	"src-go/internal/bus",
	"src-go/internal/ccylimits",
	"src-go/internal/ccystart",
	"src-go/internal/containerimages",
	"src-go/internal/desktopenv",
	"src-go/internal/engine",
	"src-go/internal/lightning",
	"src-go/internal/matrixclients",
	"src-go/internal/playlock",
}

// frozenHere is every fault of the rows against the handovers: a listed tree that is still here
// and is no handover, and a handover that is no longer both listed and here.
func frozenHere(rows []Row, allowed []string, here func(string) (bool, error)) ([]string, error) {
	var faults, still []string
	for _, row := range rows {
		held, err := here(row.Tree)
		if err != nil {
			return nil, err
		}
		if !held {
			continue
		}
		still = append(still, row.Tree)
		if !slices.Contains(allowed, row.Tree) {
			faults = append(faults, row.Tree+" is listed as moved but is still here: delete it in the commit that lists it, or remove the row if this repository still owns the code")
		}
	}
	for _, tree := range allowed {
		if !slices.Contains(still, tree) {
			faults = append(faults, tree+" is a handover no more: take it off the list")
		}
	}
	return faults, nil
}

// holdsFile is whether a tree of the checkout holds any file; an absent tree holds none.
func holdsFile(tree string) (bool, error) {
	found := false
	err := filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(tree)), func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		found = true
		return fs.SkipAll
	})
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return found, err
}

func TestAFrozenTreeStillHereIsAFaultUnlessItIsAHandover(t *testing.T) {
	present := func(trees ...string) func(string) (bool, error) {
		return func(tree string) (bool, error) { return slices.Contains(trees, tree), nil }
	}
	rows := []Row{{Tree: "src-go/a"}, {Tree: "src-go/b"}}
	for name, c := range map[string]struct {
		allowed []string
		here    func(string) (bool, error)
		want    []string
	}{
		"every tree deleted":                {nil, present(), nil},
		"a live tree frozen":                {nil, present("src-go/a"), []string{"src-go/a is listed as moved but is still here"}},
		"a handover":                        {[]string{"src-go/a"}, present("src-go/a"), nil},
		"a handover whose tree is deleted":  {[]string{"src-go/a"}, present(), []string{"src-go/a is a handover no more"}},
		"a handover that is listed nowhere": {[]string{"src-go/c"}, present("src-go/c"), []string{"src-go/c is a handover no more"}},
	} {
		got, err := frozenHere(rows, c.allowed, c.here)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.EqualFunc(got, c.want, strings.HasPrefix) {
			t.Errorf("%s: faults %q, want %q", name, got, c.want)
		}
	}
	unreadable := errors.New("unreadable")
	if _, err := frozenHere(rows, nil, func(string) (bool, error) { return false, unreadable }); !errors.Is(err, unreadable) {
		t.Errorf("a tree that cannot be looked at gave %v, want its error", err)
	}
}

// Rows for code this repository still ran froze it, and held its fixes back, for weeks
// (Plan 00270 Task 4.5). A tree is listed when it is deleted here, never before.
func TestNoTreeStillHereIsNewlyFrozen(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(TablePath)))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(string(body))
	if err != nil {
		t.Fatal(err)
	}
	faults, err := frozenHere(rows, handovers, holdsFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range faults {
		t.Error(fault)
	}
}
