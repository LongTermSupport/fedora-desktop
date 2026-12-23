package diskspace

import (
	"strings"
	"testing"
)

// A btrfs root with its /home subvolume on one device, a second btrfs device, an ext4 data disk,
// a read-only btrfs image and a btrfs loop device: each writable local btrfs device is named once,
// by the first mount point the table gives it.
const btrfsTable = `22 1 0:33 /root / rw,relatime shared:1 - btrfs /dev/nvme0n1p3 rw,subvol=/root
23 22 0:33 /home /home rw,relatime shared:2 - btrfs /dev/nvme0n1p3 rw,subvol=/home
24 22 0:50 / /data\040pool rw,relatime shared:3 - btrfs /dev/sda1 rw
25 22 259:4 / /ext rw,relatime shared:4 - ext4 /dev/sdb1 rw
26 22 0:60 / /snap/image ro,relatime shared:5 - btrfs /dev/sdc1 ro
27 22 7:0 / /mnt/img rw,relatime shared:6 - btrfs /dev/loop0 rw
`

func TestBtrfsMountsIsOnePointPerWritableLocalBtrfsDevice(t *testing.T) {
	got := strings.Join(BtrfsMounts(btrfsTable), "|")
	if want := "/|/data pool"; got != want {
		t.Fatalf("BtrfsMounts = %q, want %q", got, want)
	}
}

func TestBtrfsMountsOfATableWithNoBtrfsIsEmpty(t *testing.T) {
	table := "24 22 259:4 / /ext rw,relatime shared:4 - ext4 /dev/sdb1 rw\n"
	if got := BtrfsMounts(table); len(got) != 0 {
		t.Fatalf("BtrfsMounts = %q, want none", got)
	}
}
