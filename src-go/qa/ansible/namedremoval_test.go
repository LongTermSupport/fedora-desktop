package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// namedRemovalFixtureDir is the repository's fixtures for container-removed-by-name.
var namedRemovalFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-container-removed-by-name")

func readNamedRemovalFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(namedRemovalFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestContainerRemovedByNameProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readNamedRemovalFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 24 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := removedByName("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestContainerRemovedByNameIsSilentOnTheCleanFixture(t *testing.T) {
	findings := removedByName("clean.yml", readNamedRemovalFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestContainerRemovedByNameSaysWhatIsRemovedAndWhatWouldProveIt(t *testing.T) {
	list := "- ansible.builtin.command: podman rm example-tests\n"
	got := removedByName("tasks/x.yml", []byte(list))
	want := []string{"tasks/x.yml:1: " + ruleNamedRemoval + ": removes the container \"example-tests\" for its name " +
		"alone, which may be the person's own; remove it only when a label, or a stat of a file only this repository's " +
		"install writes, shows this repository made it"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

// Evidence counts only from a task that ran before the removal, and only from its latest answer.
func TestContainerRemovedByNameTakesOnlyEvidenceAlreadyGathered(t *testing.T) {
	stat := "- ansible.builtin.stat:\n    path: /opt/x\n  register: made\n"
	exists := "- ansible.builtin.command: podman container exists x\n  register: made\n"
	remove := "- ansible.builtin.command: podman rm x\n  when: made.stat.exists\n"
	looped := "- ansible.builtin.command: podman rm x\n  when: made.results[0].stat.exists\n"
	longer := "- ansible.builtin.command: podman rm x\n  when: made_up.stat.exists\n"
	for name, c := range map[string]struct {
		list string
		want int
	}{
		"stat first":             {stat + remove, 0},
		"a looped stat":          {stat + looped, 0},
		"another register":       {stat + longer, 1},
		"stat after":             {remove + stat, 1},
		"register taken over":    {stat + exists + remove, 1},
		"a name-only probe":      {exists + remove, 1},
		"a script bash refuses":  {"- ansible.builtin.shell: 'podman rm x; ('\n", 0},
		"no name, all of them":   {"- ansible.builtin.command: podman rm --all\n", 1},
		"all, in short":          {"- ansible.builtin.command: podman rmi -fa\n", 1},
		"a file called all":      {"- ansible.builtin.command: podman rm --cidfile -a\n", 0},
		"a name only a run sees": {"- ansible.builtin.shell: podman rm \"$name\"\n", 0},
		"distrobox-rm":           {"- ansible.builtin.command: distrobox-rm x\n", 1},
		"another verb":           {"- ansible.builtin.command: podman volume ls x\n", 0},
		"args cmd":               {"- ansible.builtin.command:\n  args:\n    cmd: podman rm x\n", 1},
		"a shell with no script": {"- ansible.builtin.command: bash /opt/x.bash\n", 0},
	} {
		if got := removedByName("tasks/x.yml", []byte(c.list)); len(got) != c.want {
			t.Errorf("%s: %d finding(s), want %d: %q", name, len(got), c.want, got)
		}
	}
}
