package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// skippedWriteFixtureDir is the repository's fixtures for read-of-skipped-write-in-check-mode.
var skippedWriteFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-read-of-skipped-write-in-check-mode")

func readSkippedWriteFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(skippedWriteFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestReadOfSkippedWriteProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readSkippedWriteFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 3 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := readOfSkippedWrite("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestReadOfSkippedWriteIsSilentOnTheCleanFixture(t *testing.T) {
	findings := readOfSkippedWrite("clean.yml", readSkippedWriteFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestReadOfSkippedWriteSaysWhatToDo(t *testing.T) {
	list := "- name: Write\n  ansible.builtin.get_url:\n    url: u\n    dest: /d/f\n  when: not ansible_check_mode\n" +
		"- name: Read\n  ansible.builtin.copy:\n    src: /d/f\n    dest: /e/f\n    remote_src: true\n"
	got := readOfSkippedWrite("tasks/x.yml", []byte(list))
	want := []string{"tasks/x.yml:7: " + ruleReadOfSkippedWrite + ": this copy reads on the host a file the " +
		"task at line 2 writes, and that task is skipped under ansible-playbook --check, so the dry run " +
		"finds the file missing; skip this task under --check too, with when: not ansible_check_mode"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestReadOfSkippedWriteReportsAnUnparsedFile(t *testing.T) {
	got := readOfSkippedWrite("bad.yml", []byte("a: [\n"))
	if len(got) != 1 || !strings.Contains(got[0], "cannot be parsed as YAML") {
		t.Fatalf("an unparsed file must be a finding, got %q", got)
	}
}
