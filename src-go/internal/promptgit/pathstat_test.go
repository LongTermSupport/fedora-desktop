package promptgit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A PATH directory whose git cannot be looked at (a link that loops above it, a dead mount) holds
// no git any shell could run, so it is not this command: it stays on PATH and the run goes on,
// instead of every prompt git call failing for one bad entry.
func TestPathWithoutSkipsADirectoryItCannotLookIn(t *testing.T) {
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
	got, err := PathWithout(strings.Join([]string{bad, dir}, string(os.PathListSeparator)), self)
	if err != nil || got != bad {
		t.Fatalf("PathWithout = %q, %v; want %q (the unlookable entry kept, self dropped)", got, err, bad)
	}
}

// The failures to look that mean "nothing runnable there" are told apart from the rest by their
// errno, so an error nobody anticipated still stops the run.
func TestCannotHoldAGitNamesTheErrnosOfAnUnreachableEntry(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.ENOTCONN, syscall.EIO, syscall.ELOOP, syscall.ENAMETOOLONG, syscall.ESTALE, syscall.EACCES} {
		err := &fs.PathError{Op: "stat", Path: "/mnt/x/git", Err: errno}
		if !cannotHoldAGit(err) {
			t.Errorf("%v is an entry no shell could run a git from", errno)
		}
	}
	if cannotHoldAGit(&fs.PathError{Op: "stat", Path: "/x/git", Err: syscall.EINVAL}) || cannotHoldAGit(errors.New("other")) {
		t.Error("an unanticipated failure must still stop the run")
	}
}
