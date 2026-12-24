package semgrepreport

// reportingRules are the rules that print their findings and fail nothing, each with the issue that
// makes it block. A rule is here only while its class still has known instances outside the paths it
// reads: a rule blocks once every instance is fixed (CLAUDE/DBF/2026-12-23-gate-root-not-toplevel.md).
var reportingRules = map[string]string{
	"qa-gate-bare-git":          "#791",
	"qa-suite-own-checkout-git": "#791",
}

// ReportingUntil is the issue that makes a reporting rule block, and "" for a rule that blocks.
func ReportingUntil(rule string) string { return reportingRules[rule] }
