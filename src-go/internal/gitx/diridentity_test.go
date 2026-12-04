package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A directory that is not there or is no directory has no identity; one that cannot be looked at
// is an error, never taken for one that is not there.
func TestDirIdentityTellsAFailureToLookFromAbsence(t *testing.T) {
	root := t.TempDir()
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, none := range []string{filepath.Join(root, "absent"), file} {
		if id, err := dirIdentity(none); id != "" || err != nil {
			t.Errorf("dirIdentity(%s) = %q, %v, want none", none, id, err)
		}
	}
	if id, err := dirIdentity(root); id == "" || err != nil {
		t.Errorf("dirIdentity of a directory = %q, %v", id, err)
	}
	if id, err := dirIdentity(filepath.Join(loop, "x")); id != "" || err == nil || !strings.Contains(err.Error(), "too many levels of symbolic links") {
		t.Errorf("dirIdentity below a loop = %q, %v, want the failure", id, err)
	}
}
