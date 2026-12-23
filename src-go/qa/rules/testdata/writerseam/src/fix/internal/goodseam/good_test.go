package goodseam

import (
	"os"
	"testing"
)

// A test may hand on an in-place writer: its files are its own.
func TestInPlace(t *testing.T) {
	if err := use(inPlace); err != nil {
		t.Fatal(err)
	}
	if err := use(func(p string, d []byte) error { return os.WriteFile(p, d, 0o600) }); err != nil {
		t.Fatal(err)
	}
}
