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

// noAlwaysRun is a tree whose main playbook imports nothing, so every play is optional.
var noAlwaysRun = map[string]bool{}

func TestHardeningInOptionalPlayProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readOptionalHardeningFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 10 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := hardeningInOptionalPlay(optionalPlay, body, noAlwaysRun)
	if got := findingLines(t, optionalPlay, findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestHardeningInOptionalPlayIsSilentOnTheCleanFixture(t *testing.T) {
	findings := hardeningInOptionalPlay(optionalPlay, readOptionalHardeningFixture(t, "clean.yml"), noAlwaysRun)
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

func TestHardeningInOptionalPlayJudgesOnlyPlaysNotAlwaysRun(t *testing.T) {
	body := readOptionalHardeningFixture(t, "flagged.yml")
	always := map[string]bool{"playbooks/imports/play-basic-configs.yml": true, "playbooks/playbook-main.yml": true}
	for _, rel := range []string{"playbooks/imports/play-basic-configs.yml", "playbooks/playbook-main.yml", "tasks/x.yml", "vars/x.yml"} {
		if findings := hardeningInOptionalPlay(rel, body, always); len(findings) != 0 {
			t.Fatalf("%s is always run or not a play, yet reported:\n%s", rel, strings.Join(findings, "\n"))
		}
	}
	// A play under imports/ that the main playbook does not import is as optional as one under
	// optional/.
	if findings := hardeningInOptionalPlay("playbooks/imports/play-not-imported.yml", body, always); len(findings) == 0 {
		t.Fatal("a play the main playbook does not import was not judged")
	}
}

func TestHardeningInOptionalPlayNamesTheFix(t *testing.T) {
	got := hardeningInOptionalPlay(optionalPlay, []byte("- ansible.posix.sysctl:\n    name: kernel.yama.ptrace_scope\n    value: \"1\"\n"), noAlwaysRun)
	want := []string{optionalPlay + ":2: " + ruleOptionalHardening + ": sets the kernel hardening setting " +
		"kernel.yama.ptrace_scope in a play playbook-main.yml does not always import, so an install that never runs " +
		"this play never gets it; set it in an always-run play and only read it back here"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

// mainTree is a main playbook importing a, which imports b; c is imported only on a condition,
// and d not at all.
func mainTree() fstest.MapFS {
	return fstest.MapFS{
		"playbooks/playbook-main.yml": {Data: []byte("---\n- import_playbook: imports/play-a.yml\n" +
			"- import_playbook: imports/play-c.yml\n  when: x is defined\n")},
		"playbooks/imports/play-a.yml": {Data: []byte("---\n- import_playbook: play-b.yml\n- hosts: desktop\n  tasks: []\n")},
		"playbooks/imports/play-b.yml": {Data: []byte("---\n- hosts: desktop\n  tasks: []\n")},
		"playbooks/imports/play-c.yml": {Data: []byte("---\n- hosts: desktop\n  tasks: []\n")},
		"playbooks/imports/play-d.yml": {Data: []byte("---\n- hosts: desktop\n  tasks: []\n")},
	}
}

func TestAlwaysRunPlaysFollowsUnconditionalImports(t *testing.T) {
	got, err := alwaysRunPlays(mainTree())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"playbooks/playbook-main.yml": true, "playbooks/imports/play-a.yml": true, "playbooks/imports/play-b.yml": true}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k := range want {
		if !got[k] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestAlwaysRunPlaysWithNoMainPlaybookIsEmpty(t *testing.T) {
	got, err := alwaysRunPlays(fstest.MapFS{"playbooks/imports/play-a.yml": {Data: []byte("---\n- hosts: desktop\n")}})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want an empty set", got, err)
	}
}

func TestAlwaysRunPlaysRefusesAnImportItCannotRead(t *testing.T) {
	fsys := fstest.MapFS{"playbooks/playbook-main.yml": {Data: []byte("---\n- import_playbook: imports/missing.yml\n")}}
	if _, err := alwaysRunPlays(fsys); err == nil {
		t.Fatal("an import of a missing play was not an error")
	}
}

func TestTheScanReportsHardeningInOptionalPlay(t *testing.T) {
	fsys := mainTree()
	hardening := []byte("---\n- hosts: desktop\n  tasks:\n    - ansible.posix.sysctl:\n        name: kernel.kptr_restrict\n        value: \"2\"\n")
	fsys["playbooks/imports/play-b.yml"] = &fstest.MapFile{Data: hardening}
	fsys["playbooks/imports/play-c.yml"] = &fstest.MapFile{Data: hardening}
	var f Findings
	if err := scanPlayUX(fsys, []string{"playbooks"}, &f); err != nil {
		t.Fatal(err)
	}
	reported := func(rel string) bool {
		return slices.ContainsFunc(f.PlayUX, func(v string) bool { return strings.HasPrefix(v, rel+":5: "+ruleOptionalHardening+": ") })
	}
	if reported("playbooks/imports/play-b.yml") || !reported("playbooks/imports/play-c.yml") {
		t.Fatalf("want play-c (conditional import) reported and play-b (always run) not:\n%s", strings.Join(f.PlayUX, "\n"))
	}
}
