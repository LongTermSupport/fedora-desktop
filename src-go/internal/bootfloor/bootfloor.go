// Package bootfloor is the free-space floor of /boot: no kernel is installed unless /boot has
// at least one and a half times the largest installed kernel set free, so a new kernel never
// meets a full /boot half written. A set is one kernel version's files in /boot: vmlinuz,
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

// Verdict is /boot's free space against the floor the largest set gives.
type Verdict struct {
	Free, Needed uint64
	Largest      Set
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
	return fmt.Sprintf("/boot: %d MiB free, floor %d MiB (1.5 x %d MiB, the largest kernel set, %s)",
		toMiB(v.Free), toMiB(v.Needed), toMiB(v.Largest.Bytes), v.Largest.Version)
}

// Refusal is what a kernel transaction below the floor is refused with.
func (v Verdict) Refusal() string {
	return fmt.Sprintf("/boot has %d MiB free, under its floor of %d MiB (1.5 x %d MiB, the largest installed kernel set, %s), "+
		"so a kernel update could fill it. No kernel is removed automatically. Everything but the "+
		"kernel still updates with dnf upgrade --exclude='kernel*'; for the kernel, free /boot "+
		"(dnf remove an old kernel-core version, never the running one) and update again.",
		toMiB(v.Free), toMiB(v.Needed), toMiB(v.Largest.Bytes), v.Largest.Version)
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

// Largest is the kernel set that takes the most bytes; a tie goes to the version first named.
func Largest(files []File) (Set, error) {
	sizes := map[string]uint64{}
	var order []string
	for _, f := range files {
		v := version(f.Name)
		if v == "" {
			continue
		}
		if _, seen := sizes[v]; !seen {
			order = append(order, v)
		}
		sizes[v] += f.Size
	}
	if len(order) == 0 {
		return Set{}, ErrNoKernel
	}
	best := Set{Version: order[0], Bytes: sizes[order[0]]}
	for _, v := range order[1:] {
		if sizes[v] > best.Bytes {
			best = Set{Version: v, Bytes: sizes[v]}
		}
	}
	return best, nil
}

// Judge is /boot's free space against one and a half times the largest set, rounded up. A
// /boot with no kernel set is a passing NoKernel verdict, not an error.
func Judge(files []File, free uint64) (Verdict, error) {
	set, err := Largest(files)
	if errors.Is(err, ErrNoKernel) {
		return Verdict{Free: free, NoKernel: true}, nil
	}
	if err != nil {
		return Verdict{}, err
	}
	return Verdict{Free: free, Needed: set.Bytes + (set.Bytes+1)/2, Largest: set}, nil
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
