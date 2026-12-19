package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// checkModeFixtureDir is the repository's fixtures for read-skipped-in-check-mode.
var checkModeFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-read-skipped-in-check-mode")

func readCheckModeFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(checkModeFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestReadSkippedInCheckModeProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readCheckModeFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 5 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := readSkippedInCheckMode("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestReadSkippedInCheckModeIsSilentOnTheCleanFixture(t *testing.T) {
	findings := readSkippedInCheckMode("clean.yml", readCheckModeFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestReadSkippedInCheckModeSaysWhatToDo(t *testing.T) {
	list := "- name: Read\n  ansible.builtin.command: thing\n  register: r\n  changed_when: false\n" +
		"- name: Use\n  ansible.builtin.debug:\n    msg: \"{{ r.stdout }}\"\n"
	got := readSkippedInCheckMode("tasks/x.yml", []byte(list))
	want := []string{"tasks/x.yml:2: " + ruleReadSkippedInCheck + ": this command is skipped by " +
		"ansible-playbook --check, so a later task reads its registered result empty; if it only reads, " +
		"add check_mode: false to it; if it can write (config, a cache, a state file, a login), do not: " +
		"skip it under --check and guard each task that reads its result with not ansible_check_mode"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestReadSkippedInCheckModeReportsAnUnparsedFile(t *testing.T) {
	got := readSkippedInCheckMode("bad.yml", []byte("a: [\n"))
	if len(got) != 1 || !strings.Contains(got[0], "cannot be parsed as YAML") {
		t.Fatalf("an unparsed file must be a finding, got %q", got)
	}
}
