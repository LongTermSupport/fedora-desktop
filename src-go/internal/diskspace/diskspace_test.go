package diskspace

import (
	"strings"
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

func TestUsedPercentAndGiB(t *testing.T) {
	const gib = uint64(1) << 30
	for _, c := range []struct {
		s    Space
		want uint64
	}{
		{Space{Total: 100 * gib, Free: 15 * gib}, 85},
		{Space{Total: 100 * gib, Free: 16 * gib}, 84},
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
