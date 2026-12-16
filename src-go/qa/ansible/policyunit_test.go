package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// policyUnitFixtureDir is the repository's fixtures for policy-unit-by-side-effect.
var policyUnitFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-policy-unit-by-side-effect")

func readPolicyUnitFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(policyUnitFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestPolicyUnitBySideEffectProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readPolicyUnitFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 5 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := policyUnitBySideEffect("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestPolicyUnitBySideEffectIsSilentOnTheCleanFixture(t *testing.T) {
	findings := policyUnitBySideEffect("clean.yml", readPolicyUnitFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestPolicyUnitBySideEffectNamesThePackageAndUnit(t *testing.T) {
	list := "- ansible.builtin.dnf:\n    name: [wireguard-tools, firewalld]\n"
	got := policyUnitBySideEffect("tasks/x.yml", []byte(list))
	want := []string{"tasks/x.yml:1: " + rulePolicyUnit + ": installs firewalld, which brings the unit firewalld " +
		"that Fedora's preset enables at boot, and nothing in this file sets that unit's enabled state, so the host's policy " +
		"changes at the next boot without anyone deciding it; install it only in the play that owns that policy " +
		"and sets the unit's enabled state, or act only where it is already installed"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestPolicyUnitBySideEffectReportsATaskOnce(t *testing.T) {
	list := "- ansible.builtin.dnf:\n    name: [firewalld, audit]\n"
	if got := policyUnitBySideEffect("tasks/x.yml", []byte(list)); len(got) != 1 || !strings.Contains(got[0], "firewalld") {
		t.Fatalf("want one finding naming the first policy package, got %q", got)
	}
}

func TestPolicyUnitBySideEffectSkipsUnparsableYAML(t *testing.T) {
	if got := policyUnitBySideEffect("tasks/x.yml", []byte("- a: [\n")); len(got) != 0 {
		t.Fatalf("an unparsable file reported %q", got)
	}
}

func TestPolicyUnitOwnedNeedsEnabled(t *testing.T) {
	for text, want := range map[string]bool{
		"- ansible.builtin.systemd:\n    name: auditd\n    enabled: true\n":          true,
		"- ansible.builtin.service:\n    name: auditd.service\n    enabled: false\n": true,
		"- ansible.builtin.systemd:\n    name: auditd\n    state: started\n":         false,
		"- ansible.builtin.systemd:\n    name: sshd\n    enabled: true\n":            false,
	} {
		got := policyUnitBySideEffect("t.yml", []byte("- ansible.builtin.dnf:\n    name: audit\n"+text))
		if (len(got) == 0) != want {
			t.Errorf("owned=%v expected for\n%s\ngot %q", want, text, got)
		}
	}
}
