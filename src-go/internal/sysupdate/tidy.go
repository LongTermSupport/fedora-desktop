package sysupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	// JournaldDropIn is where play-basic-configs.yml writes the journal's size cap.
	JournaldDropIn = "/etc/systemd/journald.conf.d/50-fedora-desktop-size.conf"
	// MountInfo is the mount table the free-space report reads.
	MountInfo = "/proc/self/mountinfo"
	// lowFreePercent is the free share under which a filesystem is warned about.
	lowFreePercent = 10
)

// Space is a filesystem's size and the space free to an ordinary user, in bytes.
type Space struct{ Total, Free uint64 }

// statfs is the real side of Env.Statfs. f_blocks and f_bavail count fragments (f_frsize),
// which POSIX distinguishes from the preferred I/O size.
func statfs(path string) (Space, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Space{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	if st.Frsize <= 0 {
		return Space{}, fmt.Errorf("statfs %s: fragment size %d", path, st.Frsize)
	}
	size := uint64(st.Frsize)
	return Space{Total: st.Blocks * size, Free: st.Bavail * size}, nil
}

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
// filesystem's free space, with a loud warning under 10%. It returns the parts that failed; each
// is said and journalled, and neither stops the other, since whoever runs it is about to power
// the machine off. It prunes no container images: their daily timer does, and the play holds
// that timer off for a store a prune must not touch (Plan 00289 Task 2.4, issue #650).
func Tidy(ctx context.Context, env Env) []string {
	r := &run{env: env}
	r.say.Print(env.Stderr, "Clearing regenerable data...\n")
	r.vacuum(ctx)
	r.freeSpace(ctx)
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
	mounts := localMounts(string(text))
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
		r.say.Print(r.env.Stderr, fmt.Sprintf("%s: %.1f GiB free of %.1f GiB (%d%%)\n", mount, gibOf(s.Free), gibOf(s.Total), percent))
		if percent < lowFreePercent {
			warning := fmt.Sprintf("%s has only %d%% free (%.1f GiB of %.1f GiB); reclaim shows what can go", mount, percent, gibOf(s.Free), gibOf(s.Total))
			r.say.Print(r.env.Stderr, "\n*** WARNING: "+warning+" ***\n\n")
			r.Journal(ctx, warning)
		}
	}
	if len(bad) > 0 {
		r.failed("free space report", errors.Join(bad...))
	}
}

// localMounts is the mount table's local writable filesystems, one mount point per device, in
// table order: a device mounted twice (btrfs subvolumes) shares one free space. A read-only
// filesystem fills from nowhere, and a loop device is an image, so neither is judged.
func localMounts(table string) []string {
	seen := map[string]bool{}
	var mounts []string
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		sep := indexOfField(fields, "-", 6)
		if sep < 6 || len(fields) < sep+3 {
			continue
		}
		device, point, opts, source := fields[2], unescapeMount(fields[4]), fields[5], fields[sep+2]
		readOnly := opts == "ro" || strings.HasPrefix(opts, "ro,")
		if readOnly || !strings.HasPrefix(source, "/dev/") || strings.HasPrefix(source, "/dev/loop") || seen[device] {
			continue
		}
		seen[device] = true
		mounts = append(mounts, point)
	}
	return mounts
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

// unescapeMount turns the mount table's octal escapes (\040 for a space) back into characters.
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

func gibOf(b uint64) float64 { return float64(b) / float64(uint64(1)<<30) }
