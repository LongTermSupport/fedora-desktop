package sysupdate

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/diskspace"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// btrfsFloorGiB is the unallocated space under which a btrfs filesystem is warned about. btrfs
// hands its whole device out as chunks, and a filesystem with no unallocated space cannot make a
// new one, so its free space inside the chunks stops counting (Plan 00297, L1).
const btrfsFloorGiB = 50

// unallocatedPrefix starts the Overall block's total; the per-device "Unallocated:" lines below
// it are not the figure.
const unallocatedPrefix = "Device unallocated:"

// unallocatedBytes is the "Device unallocated" figure of `btrfs filesystem usage -b`.
func unallocatedBytes(usage string) (uint64, error) {
	for line := range strings.Lines(usage) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), unallocatedPrefix)
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(rest), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("btrfs usage: %q is not a byte count: %w", strings.TrimSpace(rest), err)
		}
		return n, nil
	}
	return 0, errors.New("btrfs usage prints no \"" + unallocatedPrefix + "\" line")
}

// btrfsReport prints each local writable btrfs filesystem's unallocated space once and warns
// loudly, on stderr and in the journal, about any under the floor. A host with no btrfs
// filesystem prints nothing; a figure that cannot be read is a failed part, never a pass.
func (r *run) btrfsReport(ctx context.Context) {
	text, err := r.env.ReadFile(MountInfo)
	if err != nil {
		// freeSpace read the same table a moment ago and named this failure; a second part for
		// one cause would only hide the first.
		return
	}
	var bad []error
	for _, mount := range diskspace.BtrfsMounts(string(text)) {
		res, err := r.env.Runner.Run(ctx, execx.Cmd{Name: "btrfs", Args: []string{"filesystem", "usage", "-b", mount}})
		if err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", mount, err))
			continue
		}
		free, err := unallocatedBytes(string(res.Stdout))
		if err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", mount, err))
			continue
		}
		r.say.Print(r.env.Stderr, fmt.Sprintf("%s: %.1f GiB unallocated (floor %d GiB)\n", mount, diskspace.GiB(free), btrfsFloorGiB))
		if free < btrfsFloorGiB<<30 {
			warning := fmt.Sprintf("%s has only %.1f GiB unallocated, under its floor of %d GiB; "+
				"if its data chunks are mostly empty, the safe first step is btrfs balance start -dusage=0 %s "+
				"(it moves nothing and frees the empty chunks), then the monthly balance's rising usage list reclaims the rest; "+
				"if they are full, reclaim shows what can go", mount, diskspace.GiB(free), btrfsFloorGiB, mount)
			r.say.Print(r.env.Stderr, "\n*** WARNING: "+warning+" ***\n\n")
			r.Journal(ctx, warning)
		}
	}
	if len(bad) > 0 {
		r.failed("btrfs unallocated report", errors.Join(bad...))
	}
}
