package semgrepreport

import (
	"os"
	"regexp"
	"testing"
)

// A row names a rule of the shell rule file, so a renamed or removed rule leaves none behind.
func TestEveryReportingRuleExistsAndNamesItsIssue(t *testing.T) {
	rules, err := os.ReadFile("../../../../.semgrep/bash-conventions.yml")
	if err != nil {
		t.Fatal(err)
	}
	for rule, issue := range reportingRules {
		if !regexp.MustCompile(`(?m)^  - id: ` + regexp.QuoteMeta(rule) + `$`).Match(rules) {
			t.Errorf("%s is no rule of .semgrep/bash-conventions.yml", rule)
		}
		if !regexp.MustCompile(`^#[0-9]+$`).MatchString(issue) || ReportingUntil(rule) != issue {
			t.Errorf("%s names no issue that makes it block: %q", rule, issue)
		}
	}
	if got := ReportingUntil("bash-error-hiding"); got != "" {
		t.Errorf("a blocking rule reads as reporting until %s", got)
	}
}
