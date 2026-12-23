// Package diskspace says which local filesystems a machine has and how full each is: the local
// writable filesystems of the mount table, once per device, and the size and free space statfs
// gives. The tidy of shutdown-with-update (internal/sysupdate) and the disk alert
// (internal/diskalert) both judge the disks through it, so those two cannot disagree on what a
// disk is.
package diskspace

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
	"syscall"
)

// MountInfo is the mount table LocalMounts reads.
const MountInfo = "/proc/self/mountinfo"

// Space is the size of a filesystem and the space free to an ordinary user, in bytes.
type Space struct{ Total, Free uint64 }

// UsedPercent is the whole percent of the filesystem an ordinary user cannot write to, rounded
// down, for a person to read. A filesystem of no size counts as full.
func (s Space) UsedPercent() uint64 {
	if s.Total == 0 {
		return 100
	}
	return (s.Total - min(s.Free, s.Total)) * 100 / s.Total
}

// AtLeast is whether at least pct percent is used, compared exactly, so a share just under the
// line is never rounded onto it. A filesystem of no size counts as full.
func (s Space) AtLeast(pct uint64) bool {
	if s.Total == 0 {
		return true
	}
	// used*100 >= Total*pct, each product in 128 bits so no size overflows.
	usedHi, usedLo := bits.Mul64(s.Total-min(s.Free, s.Total), 100)
	lineHi, lineLo := bits.Mul64(s.Total, pct)
	return usedHi > lineHi || (usedHi == lineHi && usedLo >= lineLo)
}

// Statfs measures the filesystem holding path. f_blocks and f_bavail count fragments
// (f_frsize), which POSIX distinguishes from the preferred I/O size.
func Statfs(path string) (Space, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Space{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	return FromStatfs(path, st)
}

// FromStatfs is the space st reports for the filesystem holding path, sized by the fragment
// size, which must be positive.
func FromStatfs(path string, st syscall.Statfs_t) (Space, error) {
	if st.Frsize <= 0 {
		return Space{}, fmt.Errorf("statfs %s: fragment size %d", path, st.Frsize)
	}
	size := uint64(st.Frsize)
	return Space{Total: st.Blocks * size, Free: st.Bavail * size}, nil
}

// LocalMounts is the local writable filesystems of the mount table, one mount point per device,
// in table order: a device mounted twice (btrfs subvolumes) shares one free space. A read-only
// filesystem fills from nowhere, and a loop device is an image, so neither is judged.
func LocalMounts(table string) []string {
	var mounts []string
	for _, points := range LocalDevices(table) {
		mounts = append(mounts, points[0])
	}
	return mounts
}

// LocalDevices is every writable mount point of each local device, devices in the order the
// table first names them and each device's points in table order, for a caller that must fall
// back to another point of a device when the first cannot be reached.
func LocalDevices(table string) [][]string {
	return devicesOfType(table, "")
}

// BtrfsMounts is one mount point of each local writable btrfs device, in table order: the
// subvolumes of a device share its unallocated space, so one point asks for all of them.
func BtrfsMounts(table string) []string {
	var mounts []string
	for _, points := range devicesOfType(table, "btrfs") {
		mounts = append(mounts, points[0])
	}
	return mounts
}

// devicesOfType is LocalDevices narrowed to one filesystem type; an empty type keeps them all.
func devicesOfType(table, fstype string) [][]string {
	index := map[string]int{}
	var devices [][]string
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		sep := indexOfField(fields, "-", 6)
		if sep < 6 || len(fields) < sep+3 {
			continue
		}
		device, point, opts, source := fields[2], unescapeMount(fields[4]), fields[5], fields[sep+2]
		readOnly := opts == "ro" || strings.HasPrefix(opts, "ro,")
		if readOnly || !strings.HasPrefix(source, "/dev/") || strings.HasPrefix(source, "/dev/loop") {
			continue
		}
		if fstype != "" && fields[sep+1] != fstype {
			continue
		}
		if i, ok := index[device]; ok {
			devices[i] = append(devices[i], point)
			continue
		}
		index[device] = len(devices)
		devices = append(devices, []string{point})
	}
	return devices
}

// indexOfField is the first field equal to want at or after from: the separator follows the
// six fixed fields, so a mount point or root named "-" is never taken for it.
func indexOfField(fields []string, want string, from int) int {
	for i := from; i < len(fields); i++ {
		if fields[i] == want {
			return i
		}
	}
	return -1
}

// unescapeMount turns the octal escapes of the mount table (\040 for a space) back into
// characters.
func unescapeMount(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// GiB is a byte count in gibibytes, for a person to read.
func GiB(b uint64) float64 { return float64(b) / float64(uint64(1)<<30) }
