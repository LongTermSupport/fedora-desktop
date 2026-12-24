package qatrees

import (
	"strings"
	"testing"
	"testing/fstest"
)

const table = "# a comment\n\nshell\t.claude/hooks\nshell\tCLAUDE/Plan/mkplan.bash\nshell\tboth\npython\tboth\npython\tpyonly\n"

// The parser and the judgement of a file are the kit's, and its tests hold them; these hold what
// stays here: where the table lives and that the binding reads it.

func TestLoadReadsTheTableAtFileAndNamesOneThatIsMissing(t *testing.T) {
	if File != "scripts/qa-trees.tsv" {
		t.Fatalf("the table moved: %s", File)
	}
	if _, err := Load(fstest.MapFS{}); err == nil || !strings.Contains(err.Error(), File) {
		t.Fatalf("a missing table loaded, or its error does not name it: %v", err)
	}
	tab, err := Load(fstest.MapFS{File: {Data: []byte(table)}})
	if err != nil || len(tab.Shell) != 3 || len(tab.Python) != 2 {
		t.Fatalf("%+v %v", tab, err)
	}
}

func TestParseNamesTheTableItRefuses(t *testing.T) {
	if _, err := Parse(strings.NewReader("shell\tx\n"), "the base's "+File); err == nil || !strings.Contains(err.Error(), "the base's "+File) {
		t.Fatalf("a table with no python row passed, or its error does not name it: %v", err)
	}
	tab, err := Parse(strings.NewReader(table), File)
	if err != nil || strings.Join(tab.Python, ",") != "both,pyonly" {
		t.Fatalf("%+v %v", tab, err)
	}
}
