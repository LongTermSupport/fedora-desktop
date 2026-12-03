package goodstat

import (
	"os"
	"testing"
)

// A test is not judged: it looks at a tree it made itself.
func TestTree(t *testing.T) {
	if _, err := os.Stat(t.TempDir()); err != nil {
		t.Fatal("not there")
	}
}
