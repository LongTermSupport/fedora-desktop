package promptgit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A PATH directory whose git is not there is kept; one whose git cannot be looked at (a link
// that loops above it) might hold this command, so PATH cannot be cleaned and the run refuses.
func TestPathWithoutRefusesADirectoryItCannotLookIn(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "git")
	if err := os.WriteFile(self, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(loop, "bin")
	_, err := PathWithout(strings.Join([]string{bad, dir}, string(os.PathListSeparator)), self)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(bad, "git")) {
		t.Fatalf("err = %v, want the git that cannot be looked at named", err)
	}
}
