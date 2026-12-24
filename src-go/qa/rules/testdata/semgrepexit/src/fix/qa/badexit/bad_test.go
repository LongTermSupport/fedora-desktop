package badexit

import (
	"testing"

	"fix/qa/internal/proc"
)

// TestScanned is a test that runs real semgrep in JSON mode: the hazard is the same there.
func TestScanned(t *testing.T) {
	res, err := proc.Run("semgrep", "--json", "--quiet", ".")
	if err != nil || res.Code >= 2 { // want `semgrep's exit status judged outside semgrepreport`
		t.Fatalf("semgrep: %v\n%s", err, res.Stderr)
	}
}
