package rclonerc

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// cannotStat answers a stat of one name with a failure that is not absence.
type cannotStat struct {
	fs.FS

	name string
}

func (c cannotStat) Stat(name string) (fs.FileInfo, error) {
	if name == c.name {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: syscall.EACCES}
	}
	return fs.Stat(c.FS, name)
}

// A process that ends while it is read is passed over; one whose command line cannot be looked
// at is not an ended one, and the listing says so instead of going without it.
func TestMountsSaysWhenAProcessCannotBeLookedAt(t *testing.T) {
	f := &execx.Fake{}
	findmntJSON(f, `{"filesystems":[{"source":"lib:/Photos","target":"/home/u/mnt/lib"}]}`)
	proc := mountProc()
	proc["60/cmdline"] = cmdline("rclone", "mount", "x:", "/x")
	c := client(t, f, "", proc)
	c.Proc = cannotStat{FS: proc, name: "60/cmdline"}
	_, err := c.Mounts(context.Background())
	if !errors.Is(err, syscall.EACCES) || !strings.Contains(err.Error(), "60/cmdline") {
		t.Fatalf("err = %v, want the failure to look at 60/cmdline", err)
	}
}

func TestMountsPassesOverAProcessThatEnded(t *testing.T) {
	f := &execx.Fake{}
	findmntJSON(f, `{"filesystems":[{"source":"lib:/Photos","target":"/home/u/mnt/lib"}]}`)
	proc := mountProc()
	proc["60"] = &fstest.MapFile{Mode: fs.ModeDir} // listed, with no cmdline inside
	c := client(t, f, "", proc)
	if _, err := c.Mounts(context.Background()); err != nil {
		t.Fatalf("a process that ended: %v", err)
	}
}
