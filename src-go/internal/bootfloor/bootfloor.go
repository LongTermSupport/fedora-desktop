// Package bootfloor is the free-space floor of /boot: no kernel is installed unless /boot has
// at least one and a half times the newest installed kernel set free, so a new kernel never
// meets a full /boot half written. The newest set, not the largest, because the next kernel
// is built the way the newest was: after the nouveau omit the old sets keep their large
// initramfs, and a floor sized by them would hold every kernel update, so none would ever roll
// them off. A set is one kernel version's files in /boot: vmlinuz,
// initramfs (with its kdump image, if any), System.map and config. The rescue image is no set:
// a kernel update never makes another, and a /boot with no kernel set at all (a UKI, ostree,
// a container) has no floor. update-only holds the kernel back below the floor, the dnf
// actions hook runs `update-only --boot-floor` before every kernel transaction, and the
// shutdown tidy warns of it (internal/sysupdate). Nothing here removes a kernel.
package bootfloor

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Dir is where Fedora puts each kernel's files.
const Dir = "/boot"

// rescuePrefix marks the rescue image's version (vmlinuz-0-rescue-<machine-id>).
const rescuePrefix = "0-rescue-"

// ErrNoKernel is a /boot holding no kernel set, so there is nothing to size the floor by.
var ErrNoKernel = errors.New("/boot holds no kernel set (vmlinuz-<version>, initramfs-<version>.img) to size the floor by")

// File is one entry of /boot: its name and size in bytes.
type File struct {
	Name string
	Size uint64
}

// Set is one kernel version and the bytes its files take in /boot.
type Set struct {
	Version string
	Bytes   uint64
}

// Verdict is /boot's free space against the floor the newest set gives.
type Verdict struct {
	Free, Needed uint64
	Newest       Set
	// NoKernel is a /boot with no kernel set in it (a UKI, ostree, a container): no kernel
	// lands there, so no floor applies and the verdict passes.
	NoKernel bool
}

// OK is whether /boot has at least the floor free.
func (v Verdict) OK() bool { return v.NoKernel || v.Free >= v.Needed }

// Summary is the verdict in one line, for a report.
func (v Verdict) Summary() string {
	if v.NoKernel {
		return "/boot: no kernel set in /boot (no vmlinuz-<version>: a UKI, ostree or a container), so no floor applies"
	}
	return fmt.Sprintf("/boot: %d MiB free, floor %d MiB (1.5 x %d MiB, the newest kernel set, %s)",
		toMiB(v.Free), toMiB(v.Needed), toMiB(v.Newest.Bytes), v.Newest.Version)
}

// Refusal is what a kernel transaction below the floor is refused with.
func (v Verdict) Refusal() string {
	return fmt.Sprintf("/boot has %d MiB free, under its floor of %d MiB (1.5 x %d MiB, the newest installed kernel set, %s), "+
		"so a kernel update could fill it. No kernel is removed automatically. Everything but the "+
		"kernel still updates with dnf upgrade --exclude='kernel*'; for the kernel, free /boot "+
		"(dnf remove an old kernel-core version, never the running one) and update again.",
		toMiB(v.Free), toMiB(v.Needed), toMiB(v.Newest.Bytes), v.Newest.Version)
}

func toMiB(b uint64) uint64 { return b >> 20 }

// version is the kernel version a /boot file belongs to, or "" for a file of no set.
func version(name string) string {
	var v string
	switch {
	case strings.HasPrefix(name, "vmlinuz-"):
		v = strings.TrimPrefix(name, "vmlinuz-")
	case strings.HasPrefix(name, "System.map-"):
		v = strings.TrimPrefix(name, "System.map-")
	case strings.HasPrefix(name, "config-"):
		v = strings.TrimPrefix(name, "config-")
	case strings.HasPrefix(name, "initramfs-") && strings.HasSuffix(name, ".img"):
		v = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(name, "initramfs-"), ".img"), "kdump")
	}
	if strings.HasPrefix(v, rescuePrefix) {
		return ""
	}
	return v
}

// Newest is the newest kernel set by version order (compareVersions); the rescue image is no
// set. The next kernel is built the way the newest one was, so its set is the one that predicts
// what a kernel update will need.
func Newest(files []File) (Set, error) {
	sizes := map[string]uint64{}
	var best string
	for _, f := range files {
		v := version(f.Name)
		if v == "" {
			continue
		}
		if best == "" || compareVersions(v, best) > 0 {
			best = v
		}
		sizes[v] += f.Size
	}
	if best == "" {
		return Set{}, ErrNoKernel
	}
	return Set{Version: best, Bytes: sizes[best]}, nil
}

// compareVersions orders two kernel versions the way rpm orders a version-release: below zero
// when a is older than b. Each is split into runs of digits and runs of letters (every other
// character only separates them), and the runs are compared in turn: two numbers by value (so
// 6.9 is older than 6.18), two words alphabetically, a number newer than a word (so
// 6.19.0-0.rc3 is older than 6.19.0-200), and where all the runs of one are used up the one with
// runs left is newer (so a +debug set is newer than its plain twin). Never string order, never a
// file's time.
func compareVersions(a, b string) int {
	as, bs := runs(a), runs(b)
	for i := 0; i < len(as) && i < len(bs); i++ {
		if c := compareRun(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}

func compareRun(a, b string) int {
	aNum, bNum := isDigit(a[0]), isDigit(b[0])
	switch {
	case aNum && !bNum:
		return 1
	case !aNum && bNum:
		return -1
	case aNum:
		a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
		if len(a) != len(b) {
			return len(a) - len(b)
		}
	}
	return strings.Compare(a, b)
}

// runs is s split into its runs of digits and runs of ASCII letters, in order.
func runs(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		if !isDigit(s[i]) && !isLetter(s[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && isDigit(s[j]) == isDigit(s[i]) && (isDigit(s[j]) || isLetter(s[j])) {
			j++
		}
		out = append(out, s[i:j])
		i = j
	}
	return out
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// Judge is /boot's free space against one and a half times the newest set, rounded up. A
// /boot with no kernel set is a passing NoKernel verdict, not an error.
func Judge(files []File, free uint64) (Verdict, error) {
	set, err := Newest(files)
	if errors.Is(err, ErrNoKernel) {
		return Verdict{Free: free, NoKernel: true}, nil
	}
	if err != nil {
		return Verdict{}, err
	}
	return Verdict{Free: free, Needed: set.Bytes + (set.Bytes+1)/2, Newest: set}, nil
}

// ReadDir is the regular files of dir with their sizes.
func ReadDir(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var files []File
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, fmt.Errorf("stat %s/%s: %w", dir, e.Name(), err)
		}
		size := info.Size()
		if size < 0 {
			return nil, fmt.Errorf("stat %s/%s: negative size %d", dir, e.Name(), size)
		}
		files = append(files, File{Name: e.Name(), Size: uint64(size)})
	}
	return files, nil
}
