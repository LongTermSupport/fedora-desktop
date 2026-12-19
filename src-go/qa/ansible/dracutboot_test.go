package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// dracutBootFixtureDir is the repository's fixtures for dracut-into-boot.
var dracutBootFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-dracut-into-boot")

func readDracutBootFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dracutBootFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestDracutIntoBootProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readDracutBootFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.Contains(line, "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 5 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := dracutIntoBoot("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestDracutIntoBootIsSilentOnTheCleanFixture(t *testing.T) {
	if findings := dracutIntoBoot("clean.yml", readDracutBootFixture(t, "clean.yml")); len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestDracutIntoBootSaysWhatToDo(t *testing.T) {
	got := dracutIntoBoot("tasks/x.yml", []byte("- name: Rebuild\n  ansible.builtin.command: dracut -f\n  changed_when: true\n"))
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/x.yml:2: "+ruleDracutIntoBoot+": ") ||
		!strings.Contains(got[0], "tasks/nvidia-boot-image.yml") {
		t.Fatalf("got %q", got)
	}
}
