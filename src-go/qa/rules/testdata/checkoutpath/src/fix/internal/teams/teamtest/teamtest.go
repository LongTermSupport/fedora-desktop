// Package teamtest is the fake machine the teams tests run on: its helpers plant a test's own
// world outside a _test.go file, so the package is not judged.
package teamtest

import (
	"os"
	"path/filepath"
	"testing"
)

// PlantSeat plants a seat in a test's checkout.
func PlantSeat(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".claude", "ccy", "pingbus", "seats"), 0o700); err != nil {
		t.Fatal(err)
	}
}

// Clear needs no testing parameter to be scaffolding here.
func Clear(dir string) error {
	return os.RemoveAll(filepath.Join(dir, ".claude/ccy/pingbus"))
}
