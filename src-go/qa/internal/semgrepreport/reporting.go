package semgrepreport

import (
	"fmt"
	"regexp"
	"strings"
)

// reportingRules are the rules that print their findings and fail nothing, each with the issue that
// makes it block. A rule is here only while its class still has known instances outside the paths it
// reads: a rule blocks once every instance is fixed (CLAUDE/DBF/2026-12-23-gate-root-not-toplevel.md).
var reportingRules = map[string]string{
	"qa-gate-bare-git":          "#791",
	"qa-suite-own-checkout-git": "#791",
	"plan-root-from-git":        "#791",
	"qa-suite-cd-then-git":      "#791",
}

// ReportingUntil is the issue that makes a reporting rule block, and "" for a rule that blocks.
func ReportingUntil(rule string) string { return reportingRules[rule] }

// reportText is a line of ReportLine; unittest's progress dots can stand before one.
var reportText = regexp.MustCompile(`REPORT [a-z0-9_-]+ \(blocks with #[0-9]+\): .*`)

// ReportLine is the line for one finding of a rule that does not block until issue. Every host of such a
// rule prints this form (tests/helpers/test_git_top.py writes it itself), so a runner can show it.
func ReportLine(rule, issue, at string) string {
	return fmt.Sprintf("REPORT %s (blocks with %s): %s", rule, issue, at)
}

// ReportLines is the report lines in a passing check's output, indented for the runner's stdout, where
// they stand under the check's own line. Everything else a passing check wrote stays unseen.
func ReportLines(output string) string {
	var out strings.Builder
	for _, line := range reportText.FindAllString(output, -1) {
		out.WriteString("  " + line + "\n")
	}
	return out.String()
}
