package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// optionalHardeningFixtureDir is the repository's fixtures for hardening-in-optional-play.
var optionalHardeningFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-hardening-in-optional-play")

func readOptionalHardeningFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(optionalHardeningFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

const optionalPlay = "playbooks/imports/optional/common/play-x.yml"

func TestHardeningInOptionalPlayProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readOptionalHardeningFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 6 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := hardeningInOptionalPlay(optionalPlay, body)
	if got := findingLines(t, optionalPlay, findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestHardeningInOptionalPlayIsSilentOnTheCleanFixture(t *testing.T) {
	findings := hardeningInOptionalPlay(optionalPlay, readOptionalHardeningFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestHardeningInOptionalPlayJudgesOnlyOptionalPlays(t *testing.T) {
	body := readOptionalHardeningFixture(t, "flagged.yml")
	for _, rel := range []string{"playbooks/imports/play-basic-configs.yml", "tasks/x.yml", "playbooks/playbook-main.yml"} {
		if findings := hardeningInOptionalPlay(rel, body); len(findings) != 0 {
			t.Fatalf("%s is always run, yet reported:\n%s", rel, strings.Join(findings, "\n"))
		}
	}
}

func TestHardeningInOptionalPlayNamesTheFix(t *testing.T) {
	got := hardeningInOptionalPlay(optionalPlay, []byte("- ansible.posix.sysctl:\n    name: kernel.yama.ptrace_scope\n    value: \"1\"\n"))
	want := []string{optionalPlay + ":2: " + ruleOptionalHardening + ": sets the kernel hardening setting " +
		"kernel.yama.ptrace_scope in an optional play, so an install that never runs this play never gets it; " +
		"set it in an always-run play (one playbook-main.yml imports) and only read it back here"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestTheScanReportsHardeningInOptionalPlay(t *testing.T) {
	fsys := fstest.MapFS{
		optionalPlay: {Data: []byte("#!/usr/bin/env ansible-playbook\n---\n- hosts: desktop\n  tasks:\n" +
			"    - ansible.posix.sysctl:\n        name: kernel.kptr_restrict\n        value: \"2\"\n"), Mode: 0o755},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"playbooks"}, &f); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(f.PlayUX, func(v string) bool { return strings.HasPrefix(v, optionalPlay+":6: "+ruleOptionalHardening+": ") }) {
		t.Fatalf("the scan did not report the rule:\n%s", strings.Join(f.PlayUX, "\n"))
	}
}
