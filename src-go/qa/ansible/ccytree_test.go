package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// ccyTreeFixtureDir is the repository's fixtures for ccy-tree-from-checkout.
var ccyTreeFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-ccy-tree-from-checkout")

func readCCYTreeFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(ccyTreeFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestCCYTreeFromCheckoutProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readCCYTreeFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 5 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := ccyTreeFromCheckout("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestCCYTreeFromCheckoutIsSilentOnTheCleanFixture(t *testing.T) {
	findings := ccyTreeFromCheckout("clean.yml", readCCYTreeFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestCCYTreeFromCheckoutNamesTheFix(t *testing.T) {
	got := ccyTreeFromCheckout("tasks/t.yml", []byte("- x:\n    src: \"{{ root_dir }}/files/var/local/claude-yolo/Dockerfile\"\n"))
	want := []string{"tasks/t.yml:2: " + ruleCCYTree + ": reads the checkout's ccy tree, which no host runs: " +
		"ccy is the pinned lts-agentic-ccy release (files/usr/local/share/ccy/ccy-release.pin), so read it from " +
		"\"{{ ccy_release_tree }}\"; a change to ccy goes to lts-agentic-ccy"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestTheScanReportsCCYTreeFromCheckout(t *testing.T) {
	fsys := fstest.MapFS{
		"playbooks/p.yml": {Data: []byte("#!/usr/bin/env ansible-playbook\n---\n- hosts: desktop\n  vars:\n" +
			"    v: \"{{ lookup('file', root_dir ~ '/files/var/local/claude-yolo/claude-yolo') }}\"\n  tasks: []\n"), Mode: 0o755},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"playbooks"}, &f); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(f.PlayUX, func(v string) bool { return strings.HasPrefix(v, "playbooks/p.yml:5: "+ruleCCYTree+": ") }) {
		t.Fatalf("the scan did not report the rule:\n%s", strings.Join(f.PlayUX, "\n"))
	}
}
