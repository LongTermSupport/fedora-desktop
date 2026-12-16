// Package semgrepreport is the fixture's owner of semgrep's report: its Result decodes check_id,
// and Result.Rule is the one function that may read it.
package semgrepreport

import "strings"

// Result is one match of a rule.
type Result struct {
	CheckID string `json:"check_id"`
	Path    string `json:"path"`
}

// Rule is the rule's own id.
func (r Result) Rule() string {
	return r.CheckID[strings.LastIndex(r.CheckID, ".")+1:]
}

// Describe reads the raw value outside the accessor, inside the owning package.
func (r Result) Describe() string {
	return r.Path + " " + r.CheckID // want `semgrep's raw check_id`
}
