package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// remoteDirCopyFixtureDir is the repository's fixtures for remote-dir-copy.
var remoteDirCopyFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-remote-dir-copy")

func readRemoteDirCopyFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(remoteDirCopyFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestRemoteDirCopyProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readRemoteDirCopyFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 15 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := remoteDirCopy("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestRemoteDirCopyIsSilentOnTheCleanFixture(t *testing.T) {
	findings := remoteDirCopy("clean.yml", readRemoteDirCopyFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestRemoteDirCopyNamesTheFix(t *testing.T) {
	got := remoteDirCopy("tasks/t.yml", []byte("- name: x\n  ansible.builtin.copy:\n    src: /a/\n"+
		"    remote_src: true\n    dest: /b/\n    mode: \"u=rwX,go=rX\"\n"))
	want := []string{"tasks/t.yml:2: " + ruleRemoteDirCopy + ": copies a directory on the managed host, so no mode " +
		"it gives sets the copied files: ansible-core 2.21 and later leave each file at its source's mode (a " +
		"source unpacked under umask 0077 is 0600), and earlier releases give the files' mode to the " +
		"directories too; follow it with a file task on its destination with recurse: true and a mode that " +
		"lets others read the files and enter the directories, run on every run that runs the copy (no when, " +
		"loop or tag of its own)"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestAModeCoversOnlyWhenOthersCanReadEveryFileAndEnterEveryDirectory(t *testing.T) {
	cases := []struct {
		mode string
		tag  string
		want bool
	}{
		{"0755", "", true},
		{"755", "", true},
		{"0775", "", true},
		{"02755", "", true},
		{"0700", "", false},
		{"0644", "", false},
		{"0751", "", false},
		{"0754", "", false},
		{"493", "!!int", true},  // an unquoted 0755, which YAML decodes as 493
		{"420", "!!int", false}, // an unquoted 0644
		{"u=rwX,go=rX", "", true},
		{"u=rwX,g=rX,o=rX", "", true},
		{"a+rX", "", true},
		{"+rX", "", true},
		{"u=rwX,go=u-w", "", true},
		{"o=u", "", true},
		{"u=rwX,go=", "", false},
		{"u=rwX,go=r", "", false},
		{"o+r", "", false},
		{"go-rwx", "", false},
		{"a+rX,o-x", "", false},
		{"{{ tree_mode }}", "", false},
		{"preserve", "", false},
		{"", "", false},
		{"u=rwQ", "", false},
		{"0x755", "", false},
	}
	for _, c := range cases {
		if got := modeOpensTree(c.mode, c.tag); got != c.want {
			t.Errorf("modeOpensTree(%q, %q) = %v, want %v", c.mode, c.tag, got, c.want)
		}
	}
}

func TestTheScanReportsRemoteDirCopy(t *testing.T) {
	fsys := fstest.MapFS{
		"tasks/t.yml": {Data: []byte("---\n- name: x\n  ansible.builtin.copy:\n    src: /a/\n    remote_src: true\n" +
			"    dest: /b/\n    mode: \"u=rwX,go=rX\"\n")},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"tasks"}, &f); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(f.PlayUX, func(v string) bool { return strings.HasPrefix(v, "tasks/t.yml:3: "+ruleRemoteDirCopy+": ") }) {
		t.Fatalf("the scan did not report the rule:\n%s", strings.Join(f.PlayUX, "\n"))
	}
}
