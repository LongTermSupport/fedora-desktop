package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A checkout that is not there ships no supervisor; one that cannot be looked at is an error, not
// "ships none".
func TestSupervisorShippedSaysWhenTheCheckoutCannotBeLookedAt(t *testing.T) {
	if got, err := supervisorShipped(filepath.Join(t.TempDir(), "gone")); err != nil || got {
		t.Errorf("an absent checkout: %v, %v", got, err)
	}
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(loop, "checkout")
	if _, err := supervisorShipped(dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("a checkout that cannot be looked at: %v", err)
	}
}
