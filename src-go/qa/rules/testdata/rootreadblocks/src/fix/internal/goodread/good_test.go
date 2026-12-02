package goodread

import (
	"os"
	"testing"
)

// A test reads what it planted itself.
func TestRead(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := root.ReadFile("absent"); err == nil {
		t.Fatal("read an absent file")
	}
}
