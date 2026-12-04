package tokens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A *.token entry that links to nothing is not a token; one that cannot be looked at (a link
// that loops) is not "no token" either, and the pool is refused with its name.
func TestReadPoolRefusesATokenThatCannotBeLookedAt(t *testing.T) {
	dir := pool(t, "a.2030-01-01.token")
	loop := filepath.Join(dir, "loop.2030-01-01.token")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	_, err := ReadPool(dir)
	if err == nil || !strings.Contains(err.Error(), loop) {
		t.Fatalf("ReadPool err = %v, want the token that cannot be looked at named", err)
	}
}
