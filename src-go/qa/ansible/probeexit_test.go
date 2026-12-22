package ansible

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// probeExitFixtureDir is the repository's fixtures for probe-exit-read-as-answer.
var probeExitFixtureDir = filepath.Join("..", "..", "..", "tests", "fixtures", "ansible-probe-exit-read-as-answer")

func readProbeExitFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(probeExitFixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestProbeExitReadAsAnswerProvesItselfAgainstTheFlaggedFixture(t *testing.T) {
	body := readProbeExitFixture(t, "flagged.yml")
	var want []int
	for i, line := range strings.Split(string(body), "\n") {
		if strings.HasSuffix(strings.TrimRight(line, " \r"), "# EXPECT-FINDING") {
			want = append(want, i+1)
		}
	}
	if len(want) < 8 {
		t.Fatalf("the flagged fixture marks only %d findings; it lost cases", len(want))
	}
	findings := probeExitReadAsAnswer("flagged.yml", body)
	if got := findingLines(t, "flagged.yml", findings); !slices.Equal(got, want) {
		t.Fatalf("finding lines\n got %v\nwant %v\n%s", got, want, strings.Join(findings, "\n"))
	}
}

func TestProbeExitReadAsAnswerIsSilentOnTheCleanFixture(t *testing.T) {
	findings := probeExitReadAsAnswer("clean.yml", readProbeExitFixture(t, "clean.yml"))
	if len(findings) != 0 {
		t.Fatalf("clean fixture reported:\n%s", strings.Join(findings, "\n"))
	}
}

// The in-class shapes the rule leaves out stay unreported, so a change that starts catching one
// is seen and the rule's documented limits are updated with it.
func TestProbeExitReadAsAnswerLeavesTheBeyondFixtureUnreported(t *testing.T) {
	findings := probeExitReadAsAnswer("beyond.yml", readProbeExitFixture(t, "beyond.yml"))
	if len(findings) != 0 {
		t.Fatalf("beyond fixture reported (update the rule's limits in CLAUDE/QA.md):\n%s", strings.Join(findings, "\n"))
	}
}

func TestProbeExitReadAsAnswerNamesTheLineThatReadsTheExit(t *testing.T) {
	list := "- name: Probe\n  ansible.builtin.command: rpm -q x\n  register: r\n  changed_when: false\n" +
		"  failed_when: false  # FAIL-FAST-OK: test\n- name: Use\n  ansible.builtin.debug:\n    msg: y\n  when: r.rc == 0\n"
	got := probeExitReadAsAnswer("tasks/x.yml", []byte(list))
	if len(got) != 1 || !strings.HasPrefix(got[0], "tasks/x.yml:2: "+ruleProbeExitAnswer+": ") ||
		!strings.Contains(got[0], "line 9") {
		t.Fatalf("got %q", got)
	}
}

func TestTheScanReportsProbeExitReadAsAnswerWithItsPointer(t *testing.T) {
	fsys := fstest.MapFS{
		"tasks/a.yml": {Data: []byte("- ansible.builtin.command: rpm -q x\n  register: r\n  changed_when: false\n  check_mode: false\n" +
			"  failed_when: false  # FAIL-FAST-OK: test\n- ansible.builtin.debug:\n    msg: y\n  when: r.rc != 0\n")},
	}
	var f Findings
	if err := scanPlayUX(fsys, []string{"tasks"}, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.PlayUX) != 1 || !strings.Contains(f.PlayUX[0], "tasks/a.yml:1: "+ruleProbeExitAnswer+": ") {
		t.Fatalf("got %q", f.PlayUX)
	}
	if !slices.Contains(f.Out, "    Why and how to fix: CLAUDE/QA.md#"+ruleProbeExitAnswer) {
		t.Fatalf("no pointer to the rule's documentation: %q", f.Out)
	}
}
