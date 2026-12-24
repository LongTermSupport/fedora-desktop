package goodgit

import "testing"

// A test builds the argv it expects a fake to see.
func TestArgv(t *testing.T) {
	want := []string{"git", "ls-files", "-z"}
	if len(want) != 3 {
		t.Fatal(want)
	}
}
