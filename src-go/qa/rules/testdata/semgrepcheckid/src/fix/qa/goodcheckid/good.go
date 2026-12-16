// Package goodcheckid uses semgrep's results without reading the raw check_id.
package goodcheckid

import "fix/qa/internal/semgrepreport"

// The accessor.
func rule(r semgrepreport.Result) string { return r.Rule() }

// A fake building a result writes the field; it reads nothing.
func fake() semgrepreport.Result {
	return semgrepreport.Result{CheckID: "rule", Path: "a.bash"}
}

// A field of that name decoding another key.
type check struct {
	CheckID string `json:"id"`
}

func other(c check) string { return c.CheckID }

// The key named in a literal, or written, is a fake's report, not a read.
func fakeReport(id string) map[string]any {
	m := map[string]any{"check_id": id}
	m["check_id"] = id
	return m
}

// Another key read from a map.
func path(m map[string]any) any { return m["path"] }
