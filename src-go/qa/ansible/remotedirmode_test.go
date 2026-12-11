package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// remoteDirModeFixtureDir is the repository's fixtures for remote-dir-copy-numeric-mode.
var remoteDirModeFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-remote-dir-copy-numeric-mode")

func readRemoteDirModeFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(remoteDirModeFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestRemoteDirCopyNumericModeProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readRemoteDirModeFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 6 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := remoteDirCopyNumericMode("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestRemoteDirCopyNumericModeIsSilentOnTheCleanFixture(t *testing.T) {
	findings := remoteDirCopyNumericMode("clean.yml", readRemoteDirModeFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestRemoteDirCopyNumericModeNamesTheFix(t *testing.T) {
	got := remoteDirCopyNumericMode("tasks/t.yml", []byte("- name: x\n  ansible.builtin.copy:\n    src: /a/\n"+
		"    remote_src: true\n    dest: /b/\n    mode: \"0644\"\n"))
	want := []string{"tasks/t.yml:2: " + ruleRemoteDirMode + ": copies a directory on the managed host with mode " +
		"\"0644\", which has no owner execute bit; ansible-core before 2.21 applies it to the directories too, " +
		"so they cannot be entered; use a symbolic mode such as \"u=rwX,go=rX\" (X: execute on directories only)"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestTheScanReportsRemoteDirCopyNumericMode(t *testing.T) {
	fsys := fstest.MapFS{
		"tasks/t.yml": {Data: []byte("---\n- name: x\n  ansible.builtin.copy:\n    src: /a/\n    remote_src: true\n" +
			"    dest: /b/\n    mode: \"0644\"\n")},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"tasks"}, &f); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(f.PlayUX, func(v string) bool { return strings.HasPrefix(v, "tasks/t.yml:3: "+ruleRemoteDirMode+": ") }) {
		t.Fatalf("the scan did not report the rule:\n%s", strings.Join(f.PlayUX, "\n"))
	}
}
