package diskspace

import (
	"strings"
	"syscall"
	"testing"
)

// A root on one device with /home a subvolume of the same, a separate /data, a read-only
// squashfs and a tmpfs: only / and /data are local writable filesystems, each counted once.
const sampleMountinfo = `22 1 0:33 /root / rw,relatime shared:1 - btrfs /dev/nvme0n1p3 rw,subvol=/root
23 22 0:33 /home /home rw,relatime shared:2 - btrfs /dev/nvme0n1p3 rw,subvol=/home
24 22 259:4 / /data\040disk rw,relatime shared:3 - ext4 /dev/sda1 rw
25 22 7:0 / /snap/thing ro,relatime shared:4 - squashfs /dev/loop0 ro
26 22 0:40 / /tmp rw,nosuid shared:5 - tmpfs tmpfs rw
`

func TestLocalMountsAreTheWritableDeviceFilesystemsOncePerDevice(t *testing.T) {
	if got := LocalMounts(sampleMountinfo); strings.Join(got, "|") != "/|/data disk" {
		t.Fatalf("want / (its /home subvolume shares the device) and the escaped /data disk, got %q", got)
	}
}

func TestLocalDevicesKeepEveryWritablePointOfADevice(t *testing.T) {
	got := LocalDevices(sampleMountinfo)
	if len(got) != 2 || strings.Join(got[0], "|") != "/|/home" || strings.Join(got[1], "|") != "/data disk" {
		t.Fatalf("want [/ /home] [/data disk], got %q", got)
	}
}

func TestAMountPointNamedLikeTheSeparatorIsNotTakenForIt(t *testing.T) {
	got := LocalMounts("24 22 259:4 / - rw,relatime shared:3 - ext4 /dev/sda1 rw\n")
	if strings.Join(got, "|") != "-" {
		t.Fatalf("got %q", got)
	}
}

func TestAMountTableLineThatIsNotAMountIsSkipped(t *testing.T) {
	if got := LocalMounts("garbage\n22 1 0:33 / / rw - btrfs\n"); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
	if got := unescapeMount(`/a\040b\0`); got != `/a b\0` {
		t.Fatalf("got %q", got)
	}
}

func TestStatfsReadsTheMachine(t *testing.T) {
	dir := t.TempDir()
	s, err := Statfs(dir)
	if err != nil || s.Total == 0 || s.Free > s.Total {
		t.Fatalf("Statfs(%s) = %+v, %v", dir, s, err)
	}
	if _, err := Statfs(dir + "/absent"); err == nil {
		t.Fatal("Statfs of a missing path must fail")
	}
}

// statfs counts blocks in fragments; the I/O size (4096 here) must not size them (issue #657).
func TestFromStatfsCountsFragmentsNotTheIOSize(t *testing.T) {
	st := syscall.Statfs_t{Bsize: 4096, Frsize: 1024, Blocks: 40960, Bavail: 10240}
	s, err := FromStatfs("/data", st)
	if err != nil || s.Total != 40<<20 || s.Free != 10<<20 {
		t.Fatalf("FromStatfs = %+v, %v; want 40 MiB total, 10 MiB free", s, err)
	}
	st.Frsize = 0
	if _, err := FromStatfs("/data", st); err == nil || !strings.Contains(err.Error(), "fragment size 0") {
		t.Fatalf("a fragment size of 0 must be refused, got %v", err)
	}
}

func TestUsedPercentAndGiB(t *testing.T) {
	const gib = uint64(1) << 30
	for _, c := range []struct {
		s    Space
		want uint64
	}{
		{Space{Total: 100 * gib, Free: 15 * gib}, 85},
		{Space{Total: 100 * gib, Free: 16 * gib}, 84},
		{Space{Total: 10000, Free: 1599}, 84},
		{Space{Total: 100, Free: 0}, 100},
		{Space{Total: 0, Free: 0}, 100},
	} {
		if got := c.s.UsedPercent(); got != c.want {
			t.Fatalf("%+v: used %d%%, want %d%%", c.s, got, c.want)
		}
	}
	if got := GiB(3 * gib); got != 3 {
		t.Fatalf("GiB = %v", got)
	}
}

// AtLeast compares exactly: 84.01% used is under an 85% line, 85.00% is on it.
func TestAtLeastComparesTheExactShareNotARoundedOne(t *testing.T) {
	for _, c := range []struct {
		s    Space
		pct  uint64
		want bool
	}{
		{Space{Total: 10000, Free: 1599}, 85, false},
		{Space{Total: 10000, Free: 1500}, 85, true},
		{Space{Total: 10000, Free: 1499}, 85, true},
		{Space{Total: 0, Free: 0}, 99, true},
		{Space{Total: 1 << 50, Free: 1 << 49}, 50, true},
	} {
		if got := c.s.AtLeast(c.pct); got != c.want {
			t.Fatalf("%+v at least %d%%: %v, want %v", c.s, c.pct, got, c.want)
		}
	}
}
