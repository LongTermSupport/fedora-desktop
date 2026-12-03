package vmtest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readableErr says why a path cannot be read: an absent path wraps fs.ErrNotExist, and a path that
// cannot be looked at (a symbolic-link loop) is an error that does not, so the two stay apart.
func TestReadableErrTellsAbsenceFromAFailureToLook(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}

	if err := readableErr(file); err != nil {
		t.Fatalf("a plain file is readable: %v", err)
	}
	if err := readableErr(filepath.Join(dir, "absent")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("an absent path must wrap fs.ErrNotExist: %v", err)
	}
	err := readableErr(loop)
	if err == nil || errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), loop) {
		t.Fatalf("a path that cannot be looked at must be a failure naming it, not absence: %v", err)
	}
}

// haveFile answers yes, no (absent, or below a file) or an error naming a path it could not look at.
func TestHaveFileTellsAbsenceFromAFailureToLook(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		path    string
		have    bool
		wantErr bool
	}{
		{"a plain file", file, true, false},
		{"an absent file", filepath.Join(dir, "absent"), false, false},
		{"below a file", filepath.Join(file, "inside"), false, false},
		{"a loop", loop, false, true},
		{"a directory", dir, false, true},
	}
	for _, tc := range cases {
		have, err := haveFile(tc.path)
		if have != tc.have || (err != nil) != tc.wantErr {
			t.Errorf("%s: haveFile = %v, %v", tc.name, have, err)
		}
	}
}
