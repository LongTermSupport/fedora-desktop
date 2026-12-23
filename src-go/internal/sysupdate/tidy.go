package sysupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/diskspace"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	// JournaldDropIn is where play-basic-configs.yml writes the size cap of the journal.
	JournaldDropIn = "/etc/systemd/journald.conf.d/50-fedora-desktop-size.conf"
	// MountInfo is the mount table the free-space report reads.
	MountInfo = diskspace.MountInfo
	// lowFreePercent is the free share under which a filesystem is warned about.
	lowFreePercent = 10
)

// Space is the size of a filesystem and the space free to an ordinary user, in bytes.
type Space = diskspace.Space

// readFile is the real side of Env.ReadFile.
func readFile(name string) ([]byte, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return b, nil
}

var capPattern = regexp.MustCompile(`^[0-9]+[KMGT]?$`)

// Tidy clears what the updates leave behind and reports the disks, after the updates and before
// the machine goes down: the journal vacuumed to the cap the play set, then each local writable
// filesystem's free space, with a loud warning under 10%, each btrfs filesystem's unallocated
// space against its 50 GiB floor, then /boot against its kernel floor
// (internal/bootfloor), with a loud warning below it. It returns the parts that failed; each
// is said and journalled, and neither stops the other, since whoever runs it is about to power
// the machine off. It prunes no container images: their daily timer does, and the play holds
// that timer off for a store a prune must not touch (Plan 00289 Task 2.4, issue #650).
func Tidy(ctx context.Context, env Env) []string {
	r := &run{env: env}
	r.say.Print(env.Stderr, "Clearing regenerable data...\n")
	r.vacuum(ctx)
	r.freeSpace(ctx)
	r.btrfsReport(ctx)
	r.bootReport(ctx)
	return r.res.Failed
}

// vacuum shrinks the journal to the drop-in's cap now, rather than at journald's next rotation.
func (r *run) vacuum(ctx context.Context) {
	limit, err := r.journalCap()
	if err == nil {
		err = r.stream(ctx, execx.Cmd{Name: "journalctl", Args: []string{"--vacuum-size=" + limit}})
	}
	if err != nil {
		r.failed("journal vacuum", err)
	}
}

// journalCap is the SystemMaxUse the play wrote, refused unless it is a plain size.
func (r *run) journalCap() (string, error) {
	text, err := r.env.ReadFile(JournaldDropIn)
	if err != nil {
		return "", fmt.Errorf("no journal size cap (play-basic-configs.yml writes %s): %w", JournaldDropIn, err)
	}
	for line := range strings.Lines(string(text)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "SystemMaxUse="); ok {
			if !capPattern.MatchString(v) {
				return "", fmt.Errorf("%s: SystemMaxUse=%q is not a size", JournaldDropIn, v)
			}
			return v, nil
		}
	}
	return "", fmt.Errorf("%s sets no SystemMaxUse (play-basic-configs.yml writes it)", JournaldDropIn)
}

// freeSpace prints each local writable filesystem's free space once, and warns loudly, on
// stderr and in the journal, about any under lowFreePercent.
func (r *run) freeSpace(ctx context.Context) {
	text, err := r.env.ReadFile(MountInfo)
	if err != nil {
		r.failed("free space report", err)
		return
	}
	mounts := diskspace.LocalMounts(string(text))
	if len(mounts) == 0 {
		r.failed("free space report", fmt.Errorf("%s lists no local writable filesystem to judge", MountInfo))
		return
	}
	var bad []error
	for _, mount := range mounts {
		s, err := r.env.Statfs(mount)
		if err != nil {
			bad = append(bad, err)
			continue
		}
		percent := s.Free * 100 / max(s.Total, 1)
		r.say.Print(r.env.Stderr, fmt.Sprintf("%s: %.1f GiB free of %.1f GiB (%d%%)\n", mount, diskspace.GiB(s.Free), diskspace.GiB(s.Total), percent))
		if percent < lowFreePercent {
			warning := fmt.Sprintf("%s has only %d%% free (%.1f GiB of %.1f GiB); reclaim shows what can go", mount, percent, diskspace.GiB(s.Free), diskspace.GiB(s.Total))
			r.say.Print(r.env.Stderr, "\n*** WARNING: "+warning+" ***\n\n")
			r.Journal(ctx, warning)
		}
	}
	if len(bad) > 0 {
		r.failed("free space report", errors.Join(bad...))
	}
}
