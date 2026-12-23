package probeexit

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const fixtureDir = "../../../../tests/fixtures/probe-exit-shell"

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func lines(found []Finding) []int {
	out := make([]int, 0, len(found))
	for _, f := range found {
		out = append(out, f.Line)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestTheRuleReportsEveryMarkedLineOfItsFixtureAndNoOther(t *testing.T) {
	text := readFixture(t, "flagged.bash")
	found, err := Findings(text)
	if err != nil {
		t.Fatal(err)
	}
	marks := FixtureMarks(text)
	if len(marks) == 0 {
		t.Fatal("the fixture marks no line")
	}
	if got := lines(found); !slices.Equal(got, marks) {
		t.Fatalf("marked %v, reported %v (%v)", marks, got, found)
	}
}

func TestTheRulePassesEveryCleanShape(t *testing.T) {
	found, err := Findings(readFixture(t, "clean.bash"))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("reported %v", found)
	}
}

func TestAScriptThatDoesNotParseIsAnError(t *testing.T) {
	if _, err := Findings("if then fi (("); err == nil {
		t.Fatal("an unparsable script was judged")
	}
}

// The shapes of rdt before issue #754's fix, each a finding.
func TestTheShapesOfIssue754AreFindings(t *testing.T) {
	cases := []struct {
		name   string
		script string
		line   int
		form   string
	}{
		{
			"a carried firewall-cmd query, negated, guarding an add",
			"if ! sudo firewall-cmd --query-rich-rule=\"$r\" >/dev/null; then\n  sudo firewall-cmd --add-rich-rule=\"$r\"\nfi\n",
			1, FormProbe,
		},
		{
			"a carried firewall-cmd query guarding a remove",
			"if sudo firewall-cmd --query-rich-rule=\"$r\" >/dev/null; then\n  sudo firewall-cmd --remove-rich-rule=\"$r\"\nfi\n",
			1, FormProbe,
		},
		{
			"firewalld's state asked directly",
			"firewall-cmd --state >/dev/null 2>&1 || echo \"not running\"\n",
			1, FormProbe,
		},
		{
			"a negative path that prints the negative answer before it exits",
			"on() {\n  systemctl --user is-active --quiet u\n}\ncase $1 in\nstatus)\n  if on; then\n    echo ON\n    exit 0\n  else\n    echo OFF\n    exit 1\n  fi\n  ;;\nesac\n",
			6, FormProbe,
		},
		{
			"a negative path that prints the negative answer before a bare exit",
			"if ! pgrep -x rclone >/dev/null; then\n  printf '%s\\n' stopped\n  exit 1\nfi\n",
			1, FormProbe,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			found, err := Findings(c.script)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(found, func(f Finding) bool { return f.Line == c.line && f.Form == c.form }) {
				t.Fatalf("no %s finding at line %d: %v", c.form, c.line, found)
			}
		})
	}
}

// A negative path that ends the run with a diagnostic, not a one-word answer, is fail-closed:
// its words on stderr, its answer word sent to stderr, or a sentence (whether a sentence is an
// answer or an error naming a guessed reason is the owner's, the record's referred P2).
func TestANegativePathEndingWithADiagnosticIsFailClosed(t *testing.T) {
	for _, say := range []string{
		`echo "rclone: off or cannot look" >&2`,
		`echo OFF >&2`,
		`printf 'off\n' 1>/dev/stderr`,
		`echo "ERROR: rclone not running"`,
	} {
		sites, err := Sites("if ! pgrep -x rclone >/dev/null; then\n  " + say + "\n  exit 1\nfi\n")
		if err != nil {
			t.Fatal(err)
		}
		if len(sites) != 1 || sites[0].Verdict != VerdictFailClosed {
			t.Fatalf("%s: sites %v", say, sites)
		}
	}
}

func TestJinjaInAPlayScriptIsReadAsWords(t *testing.T) {
	script := "{% if x %}\nif ! pgrep {{ name }} >/dev/null; then\n  echo gone\nfi\n{% endif %}\n"
	found, err := FindingsInTemplate(script)
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(found); !slices.Equal(got, []int{2}) {
		t.Fatalf("reported %v", found)
	}
}
