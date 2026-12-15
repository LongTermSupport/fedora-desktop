// Package badcheckid reads semgrep's raw check_id in every spelling the rule must catch.
package badcheckid

import (
	"fmt"

	"fix/qa/internal/semgrepreport"
)

// The issue #646 instance: the shared Result's raw value printed as the finding's rule.
func printed(r semgrepreport.Result) string {
	return fmt.Sprintf("%s %s", r.Path, r.CheckID) // want `semgrep's raw check_id`
}

// Through a pointer.
func throughPointer(r *semgrepreport.Result) string {
	return r.CheckID // want `semgrep's raw check_id`
}

// A second decoder of the key, read as well.
type ownReport struct {
	Results []struct {
		CheckID string `json:"check_id,omitempty"` // want `semgrep's raw check_id`
	} `json:"results"`
}

func compared(rep ownReport) bool {
	return rep.Results[0].CheckID == "rule" // want `semgrep's raw check_id`
}

// A tagless field json matches to the key by its name, case folded.
type folded struct {
	Check_ID string // want `semgrep's raw check_id`
}

func foldedRead(f folded) string {
	return f.Check_ID // want `semgrep's raw check_id`
}

// Promoted from an embedded result.
type wrapped struct {
	semgrepreport.Result
	extra int
}

func promoted(w wrapped) string {
	return w.CheckID // want `semgrep's raw check_id`
}

// Decoded into a map.
func fromMap(m map[string]any) any {
	return m["check_id"] // want `semgrep's raw check_id`
}

const key = "check_id"

func fromMapByConstant(m map[string]string) string {
	return m[key] // want `semgrep's raw check_id`
}
