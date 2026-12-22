package probeexit

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const fixtureDir = "../../../../tests/fixtures/probe-exit-shell"

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func lines(found []Finding) []int {
	out := make([]int, 0, len(found))
	for _, f := range found {
		out = append(out, f.Line)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestTheRuleReportsEveryMarkedLineOfItsFixtureAndNoOther(t *testing.T) {
	text := readFixture(t, "flagged.bash")
	found, err := Findings(text)
	if err != nil {
		t.Fatal(err)
	}
	marks := FixtureMarks(text)
	if len(marks) == 0 {
		t.Fatal("the fixture marks no line")
	}
	if got := lines(found); !slices.Equal(got, marks) {
		t.Fatalf("marked %v, reported %v (%v)", marks, got, found)
	}
}

func TestTheRulePassesEveryCleanShape(t *testing.T) {
	found, err := Findings(readFixture(t, "clean.bash"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("reported %v", found)
	}
}

func TestAScriptThatDoesNotParseIsAnError(t *testing.T) {
	if _, err := Findings("if then fi (("); err == nil {
		t.Fatal("an unparsable script was judged")
	}
}

func TestJinjaInAPlayScriptIsReadAsWords(t *testing.T) {
	script := "{% if x %}\nif ! pgrep {{ name }} >/dev/null; then\n  echo gone\nfi\n{% endif %}\n"
	found, err := FindingsInTemplate(script)
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(found); !slices.Equal(got, []int{2}) {
		t.Fatalf("reported %v", found)
	}
}
