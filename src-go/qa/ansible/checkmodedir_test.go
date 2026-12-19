package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// uncreatedDirFixtureDir is the repository's fixtures for write-into-uncreated-dir-in-check-mode.
var uncreatedDirFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-write-into-uncreated-dir-in-check-mode")

func readUncreatedDirFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(uncreatedDirFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestWriteIntoUncreatedDirProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readUncreatedDirFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 6 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := writeIntoUncreatedDir("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestWriteIntoUncreatedDirIsSilentOnTheCleanFixture(t *testing.T) {
	findings := writeIntoUncreatedDir("clean.yml", readUncreatedDirFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestWriteIntoUncreatedDirSaysWhatToDo(t *testing.T) {
	list := "- name: Make it\n  ansible.builtin.file:\n    path: /d\n    state: directory\n" +
		"- name: Fill it\n  ansible.builtin.copy:\n    content: x\n    dest: /d/f\n"
	got := writeIntoUncreatedDir("tasks/x.yml", []byte(list))
	want := []string{"tasks/x.yml:6: " + ruleWriteIntoUncreatedDir + ": this copy writes into a directory the " +
		"task at line 2 creates, which ansible-playbook --check only simulates, so on a host without it the " +
		"dry run fails for the missing directory; give that task a register and skip the write only " +
		"where it would make the directory, with when: not (ansible_check_mode and <register> is " +
		"changed), or skip it under --check everywhere with when: not ansible_check_mode (guard each " +
		"task that reads its result either way), never check_mode: false: a write is not run in a dry run"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestWriteIntoUncreatedDirReportsAnUnparsedFile(t *testing.T) {
	got := writeIntoUncreatedDir("bad.yml", []byte("a: [\n"))
	if len(got) != 1 || !strings.Contains(got[0], "cannot be parsed as YAML") {
		t.Fatalf("an unparsed file must be a finding, got %q", got)
	}
}
