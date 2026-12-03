package checkoutfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hostDir is a host directory outside the checkout holding one file, which a container would
// like the launcher to remove or change.
func hostDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Dir(hostFile(t))
	if err := os.Chmod(filepath.Join(dir, "host-only"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// keptHostDir fails the test unless hostDir's file is still there, as it was made.
func keptHostDir(t *testing.T, dir string) {
	t.Helper()
	keptHost(t, filepath.Join(dir, "host-only"))
	info, err := os.Stat(filepath.Join(dir, "host-only"))
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("the host file's mode was changed: %v %v", info, err)
	}
}

// C4: a file is removed as the name it is; a link at it is removed as a link, a linked directory
// leaving the checkout is refused, absent is no error and a directory is refused.
func TestRemoveFile(t *testing.T) {
	dir := checkout(t)
	if err := RemoveFile(dir, ".claude/ccy/state/x.json"); err != nil {
		t.Fatalf("absent: %v", err)
	}
	write(t, dir, ".claude/ccy/state/x.json", "{}")
	if err := RemoveFile(dir, ".claude/ccy/state/x.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".claude/ccy/state/x.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("not removed: %v", err)
	}
	host := hostFile(t)
	plantLink(t, dir, ".claude/ccy/state/x.json", host)
	if err := RemoveFile(dir, ".claude/ccy/state/x.json"); err != nil {
		t.Fatal(err)
	}
	keptHost(t, host)
	if err := os.MkdirAll(filepath.Join(dir, ".claude/ccy/state/x.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFile(dir, ".claude/ccy/state/x.json"); err == nil || !strings.Contains(err.Error(), "directory") {
		t.Fatalf("a directory was removed as a file: %v", err)
	}
	escaped := checkout(t)
	outside := hostDir(t)
	plantLink(t, escaped, ".claude/ccy", outside)
	if err := RemoveFile(escaped, ".claude/ccy/host-only"); err == nil {
		t.Fatal("a file behind a linked directory was removed")
	}
	keptHostDir(t, outside)
}

// C5: a tree is removed through the root: a link inside it is removed as a link, and a link at
// its top, or a linked directory above it, removes nothing outside the checkout.
func TestRemoveTree(t *testing.T) {
	dir := checkout(t)
	outside := hostDir(t)
	write(t, dir, ".claude/ccy/sessions/a/file", "x")
	plantLink(t, dir, ".claude/ccy/sessions/b", outside)
	if err := RemoveTree(dir, ".claude/ccy/sessions"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".claude/ccy/sessions")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("not removed: %v", err)
	}
	keptHostDir(t, outside)
	plantLink(t, dir, ".claude/ccy/sessions", outside)
	if err := RemoveTree(dir, ".claude/ccy/sessions"); err != nil {
		t.Fatal(err)
	}
	keptHostDir(t, outside)
	escaped := checkout(t)
	plantLink(t, escaped, ".claude/ccy", outside)
	if err := RemoveTree(escaped, ".claude/ccy/host-only"); err == nil {
		t.Fatal("a tree behind a linked directory was removed")
	}
	keptHostDir(t, outside)
}

// C6: only an empty directory is removed; a link, a file or a directory with entries is an error.
func TestRemoveEmptyDir(t *testing.T) {
	dir := checkout(t)
	write(t, dir, ".claude/ccy/keep", "x")
	if err := RemoveEmptyDir(dir, ".claude/ccy"); err == nil {
		t.Fatal("a directory with entries was removed")
	}
	if err := os.Remove(filepath.Join(dir, ".claude/ccy/keep")); err != nil {
		t.Fatal(err)
	}
	if err := RemoveEmptyDir(dir, ".claude/ccy"); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	plantLink(t, dir, ".claude/ccy", outside)
	if err := RemoveEmptyDir(dir, ".claude/ccy"); err == nil {
		t.Fatal("a link was removed as an empty directory")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal(err)
	}
}

// C7: the directories rel holds, links not counted; 0 when absent, and a link at rel is refused.
func TestCountDirs(t *testing.T) {
	dir := checkout(t)
	if n, err := CountDirs(dir, ".claude/ccy/sessions"); err != nil || n != 0 {
		t.Fatalf("absent: %d %v", n, err)
	}
	write(t, dir, ".claude/ccy/sessions/a/f", "x")
	write(t, dir, ".claude/ccy/sessions/b/f", "x")
	write(t, dir, ".claude/ccy/sessions/file", "x")
	plantLink(t, dir, ".claude/ccy/sessions/c", t.TempDir())
	if n, err := CountDirs(dir, ".claude/ccy/sessions"); err != nil || n != 2 {
		t.Fatalf("two directories: %d %v", n, err)
	}
	linked := checkout(t)
	plantLink(t, linked, ".claude/ccy/sessions", filepath.Join(dir, ".claude/ccy/sessions"))
	if _, err := CountDirs(linked, ".claude/ccy/sessions"); err == nil {
		t.Fatal("a linked directory was listed")
	}
}

// C8: group and other bits are cleared on every file and directory under rel, owner bits kept;
// what a link names is never changed, and a link at rel is refused.
func TestPrivateModes(t *testing.T) {
	dir := checkout(t)
	if n, err := PrivateModes(dir, ".claude"); err != nil || n != 0 {
		t.Fatalf("absent: %d %v", n, err)
	}
	write(t, dir, ".claude/a/run.sh", "x")
	write(t, dir, ".claude/b", "x")
	if err := os.Chmod(filepath.Join(dir, ".claude/a/run.sh"), 0o775); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, ".claude/b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, ".claude/a"), 0o777); err != nil {
		t.Fatal(err)
	}
	outside := hostDir(t)
	plantLink(t, dir, ".claude/out", outside)
	plantLink(t, dir, ".claude/a/f", filepath.Join(outside, "host-only"))
	n, err := PrivateModes(dir, ".claude")
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]fs.FileMode{".claude/a/run.sh": 0o700, ".claude/b": 0o600, ".claude/a": 0o700} {
		info, err := os.Lstat(filepath.Join(dir, rel))
		if err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s: %v %v, want %o", rel, info.Mode(), err, want)
		}
	}
	if n != 2 {
		t.Fatalf("changed %d, want 2", n)
	}
	keptHostDir(t, outside)
	if n, err := PrivateModes(dir, ".claude"); err != nil || n != 0 {
		t.Fatalf("a second sweep: %d %v", n, err)
	}
	linked := checkout(t)
	plantLink(t, linked, ".claude", outside)
	if _, err := PrivateModes(linked, ".claude"); err == nil {
		t.Fatal("a linked .claude was swept")
	}
	keptHostDir(t, outside)
}
