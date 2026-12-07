package absent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A path that is not there, or is below a file, is absent; a path that could not be looked at
// (a symlink loop above it) is not, and neither is no error at all.
func TestIs(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		path string
		want bool
	}{
		"missing":         {filepath.Join(root, "nope"), true},
		"below a file":    {filepath.Join(root, "file", "x"), true},
		"below a loop":    {filepath.Join(root, "loop", "x"), false},
		"present":         {root, false},
		"the loop itself": {filepath.Join(root, "loop"), false},
	} {
		_, err := os.Stat(tc.path)
		if got := Is(err); got != tc.want {
			t.Errorf("%s: Is(%v) = %v, want %v", name, err, got, tc.want)
		}
	}
	if Is(nil) {
		t.Error("Is(nil) is true")
	}
	if !Is(&fs.PathError{Op: "stat", Path: "x", Err: syscall.ENOTDIR}) || Is(errors.New("other")) {
		t.Error("Is misjudges a wrapped ENOTDIR or a plain error")
	}
}
