package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// systemWriteFixtureDir is the repository's fixtures for system-write-without-become.
var systemWriteFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-system-write-without-become")

func readSystemWriteFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(systemWriteFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestSystemWriteProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readSystemWriteFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 9 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := systemWriteWithoutBecome("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestSystemWriteIsSilentOnTheCleanFixture(t *testing.T) {
	findings := systemWriteWithoutBecome("clean.yml", readSystemWriteFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestSystemWriteLeavesATaskListToItsImporter(t *testing.T) {
	got := systemWriteWithoutBecome("tasks/t.yml", []byte("- ansible.builtin.copy:\n    dest: /etc/x\n    content: x\n"))
	if len(got) != 0 {
		t.Fatalf("a task list outside a play was judged: %q", got)
	}
}

func TestSystemWriteNamesThePathAndTheFix(t *testing.T) {
	got := systemWriteWithoutBecome("playbooks/p.yml", []byte("- hosts: all\n  tasks:\n    - ansible.builtin.copy:\n"+
		"        dest: /usr/local/bin/x\n        content: x\n"))
	want := []string{"playbooks/p.yml:3: " + ruleSystemWrite + ": writes /usr/local/bin/x, which only root may " +
		"change, in a task that does not run as root (no become: true on the task, a block around it or the " +
		"play, or a become_user other than root), so the run fails there; add become: true to the task"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestSystemWriteNamesARootOwner(t *testing.T) {
	got := systemWriteWithoutBecome("p.yml", []byte("- hosts: all\n  tasks:\n    - ansible.builtin.file:\n"+
		"        path: \"{{ d }}\"\n        owner: root\n"))
	if len(got) != 1 || !strings.Contains(got[0], ": sets owner or group root on {{ d }}, which only root may do,") {
		t.Fatalf("got %q", got)
	}
}

func TestSystemWriteReportsNothingForAFileThatIsNotYAML(t *testing.T) {
	if got := systemWriteWithoutBecome("bad.yml", []byte("a: [\n")); len(got) != 0 {
		t.Fatalf("got %q; the other rules report the parse failure", got)
	}
}

func TestTheScanReportsSystemWriteWithoutBecome(t *testing.T) {
	fsys := fstest.MapFS{
		"playbooks/p.yml": {Data: []byte("#!/usr/bin/env ansible-playbook\n---\n- hosts: desktop\n  become: false\n" +
			"  tasks:\n    - ansible.builtin.copy:\n        dest: /usr/local/bin/x\n        content: x\n"), Mode: 0o755},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"playbooks"}, &f); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(f.PlayUX, func(v string) bool { return strings.HasPrefix(v, "playbooks/p.yml:6: "+ruleSystemWrite+": ") }) {
		t.Fatalf("the scan did not report the rule:\n%s", strings.Join(f.PlayUX, "\n"))
	}
}
