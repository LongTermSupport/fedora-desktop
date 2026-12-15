package ghscopes

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

// bootHoldWorld is a repository holding the boot-hold rule file and fixture instead of
// gh-scopes'.
func bootHoldWorld(t *testing.T, files map[string]string) *world {
	t.Helper()
	rules := strings.NewReplacer("gh-scope-outside-ssot", BootHold.ruleName,
		".semgrep/gh-scopes.*", ".semgrep/boot-hold.*").Replace(rulesText)
	all := map[string]string{
		ruleFile:             "",
		fixtureFile:          "",
		BootHold.ruleFile:    rules,
		BootHold.fixtureFile: "# fixture\n# ruleid: " + BootHold.ruleName + "\n",
	}
	maps.Copy(all, files)
	return newWorld(t, withCCYProjectFiles(all))
}

// ruleHit is one semgrep match of a named rule.
type ruleHit struct {
	rule string
	path string
	line int
}

// reportOf is report, each match carrying its own rule's check_id (prefixed by the rule
// file's dotted path, as semgrep prints it).
func reportOf(scanned []string, results []ruleHit) string {
	res := make([]string, 0, len(results))
	for _, r := range results {
		res = append(res, fmt.Sprintf(`{"check_id":"tmp.rules.%s","path":%q,"start":{"line":%d}}`, r.rule, r.path, r.line))
	}
	sc := make([]string, 0, len(scanned))
	for _, s := range scanned {
		sc = append(sc, fmt.Sprintf("%q", s))
	}
	return fmt.Sprintf(`{"results":[%s],"errors":[],"paths":{"scanned":[%s],"skipped":[]}}`, strings.Join(res, ","), strings.Join(sc, ","))
}

// A rule of the file with its own class is named and summed apart from the family rule; any
// other rule of the file is reported under the family's name.
func TestAnOwnRuleFindingIsNamedAndCountedUnderItsOwnName(t *testing.T) {
	w := bootHoldWorld(t, map[string]string{"a.service": "x\n", "b.service": "x\n"})
	w.run.scan = func(files []string) string {
		return reportOf(scannable(files), []ruleHit{
			{"unit-local-bin-off-path", "b.service", 1},
			{"unit-holds-boot-target", "a.service", 4},
			{"unit-local-bin-off-path", "a.service", 1},
			{"some-sibling-rule", "a.service", 9},
		})
	}
	got := w.mainSpec(BootHold)
	wantExit(t, got, ExitFailed)
	want := "a.service:4  unit-holds-boot-target\n" +
		"a.service:9  unit-holds-boot-target\n" +
		"a.service:1  unit-local-bin-off-path\n" +
		"b.service:1  unit-local-bin-off-path\n" +
		"unit-holds-boot-target: 2 line(s) in 1 file(s) write a unit whose long start holds the boot target that wants it. See CLAUDE/QA.md \"unit-holds-boot-target\".\n" +
		"unit-local-bin-off-path: 2 line(s) in 2 file(s) run a command from ~/.local/bin in a unit whose PATH does not hold that directory. See CLAUDE/QA.md \"unit-local-bin-off-path\".\n"
	if !strings.HasPrefix(got.stdout, want) {
		t.Fatalf("stdout:\n%s\nwant it to start:\n%s", got.stdout, want)
	}
	wantIn(t, "stdout", got.stdout, "failed: 2\n")
}

// A run that found only an own rule's lines prints no family summary.
func TestOnlyTheRulesFoundAreSummed(t *testing.T) {
	w := bootHoldWorld(t, map[string]string{"a.service": "x\n"})
	w.run.scan = func(files []string) string {
		return reportOf(scannable(files), []ruleHit{{"unit-local-bin-off-path", "a.service", 1}})
	}
	got := w.mainSpec(BootHold)
	wantExit(t, got, ExitFailed)
	if strings.Contains(got.stdout, "unit-holds-boot-target") {
		t.Fatalf("a family summary with no family finding:\n%s", got.stdout)
	}
	wantIn(t, "stdout", got.stdout, "unit-local-bin-off-path: 1 line(s) in 1 file(s)")
}
