package badwindow

import "testing"

// A test states the entry it expects: not a launch, so not judged.
func TestEntry(t *testing.T) {
	if got := CCCArgs()[1]; got != "CLAUDE_CODE_AUTO_COMPACT_WINDOW=600000" {
		t.Fatal(got)
	}
}
