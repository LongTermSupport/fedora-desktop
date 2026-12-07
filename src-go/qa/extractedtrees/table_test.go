package extractedtrees

import (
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

// The table the repository ships parses, and carries no row until a tree is extracted: rows are
// added at extraction time (Plan 00270 Task 2.6), never ahead of it.
func TestTheShippedTableParses(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", TablePath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(string(body)); err != nil {
		t.Fatal(err)
	}
}
