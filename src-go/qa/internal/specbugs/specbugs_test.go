package specbugs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const spec = `# SPEC

## 9. Before

| B9  | not in section 10 | x | **Fix** |

## 10. Latent bugs

| #   | where | defect | disposition |
| --- | ----- | ------ | ----------- |
| B1  | ` + "`QC`" + ` L1 | a | **Fix**: y |
| B2  | there | b | **Keep**: z |
| B3  | there | c with a \| pipe | |
| B10 | there | d | Keep |
| B11 | there | g | **Keep**: its reason holds a \| pipe |
| xB12 | a prefixed id is not a bug number | e | **Fix** |
| B13x | nor a suffixed one | f | **Fix** |

## 11. After

| B11 | not in section 10 | x | **Fix** |
`

func TestTableReadsOnlySectionTen(t *testing.T) {
	rows, err := Table(spec)
	if err != nil {
		t.Fatal(err)
	}
	// B11's escaped pipe is inside its disposition: split on it, the cell would end at " pipe" and
	// the row would lose its Keep.
	want := map[string]Row{"B1": {}, "B2": {Kept: true}, "B3": {}, "B10": {Kept: true}, "B11": {Kept: true}}
	if len(rows) != len(want) {
		t.Fatalf("rows %v, want %v", rows, want)
	}
	for tag, w := range want {
		if got, ok := rows[tag]; !ok || got != w {
			t.Errorf("%s: got %+v (present %v), want %+v", tag, got, ok, w)
		}
	}
}

func TestTableRefusesAMissingSectionOrEmptyTableOrDuplicateRow(t *testing.T) {
	for name, text := range map[string]string{
		"no section":  "## 9. x\n| B1 | a | b | Fix |\n",
		"empty table": "## 10. Latent bugs\n\nnothing here\n",
		"duplicate":   "## 10. Latent bugs\n| B1 | a | b | Fix |\n| B1 | a | b | Fix |\n",
	} {
		if _, err := Table(text); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCheckNamesEveryTagWithNoRowOrAKeptRow(t *testing.T) {
	rows, err := Table(spec)
	if err != nil {
		t.Fatal(err)
	}
	problems := Check(rows, map[string][]string{
		"fine":    {"B1", "B3"},
		"missing": {"B1", "B75"},
		"kept":    {"B2"},
	})
	if len(problems) != 2 {
		t.Fatalf("problems %q, want 2", problems)
	}
	text := strings.Join(problems, "\n")
	for _, want := range []string{"missing: B75", "kept: B2"} {
		if !strings.Contains(text, want) {
			t.Errorf("problems lack %q: %s", want, text)
		}
	}
}

func TestFindLooksInActiveAndCompletedPlans(t *testing.T) {
	root := t.TempDir()
	write := func(rel string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(spec), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	repo := os.DirFS(root)
	if _, err := Find(repo, "SPEC-x.md"); err == nil {
		t.Error("no spec: no error")
	}
	write("CLAUDE/Plan/Completed/00001-a/SPEC-x.md")
	got, err := Find(repo, "SPEC-x.md")
	if err != nil || got != "CLAUDE/Plan/Completed/00001-a/SPEC-x.md" {
		t.Errorf("completed plan: %q %v", got, err)
	}
	if rows, err := Read(repo, "SPEC-x.md"); err != nil || len(rows) != 5 {
		t.Errorf("read: %v %v", rows, err)
	}
	write("CLAUDE/Plan/00002-b/SPEC-x.md")
	if _, err := Find(repo, "SPEC-x.md"); err == nil {
		t.Error("two specs of one name: no error")
	}
}
