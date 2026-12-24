package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// lockName is the file in a kit root whose flock serialises everything that changes the root's
// kits: placing one, and pruning.
const lockName = ".prune.lock"

// currentName is the link in a kit root that names the kit in use.
const currentName = "current"

// ErrRootBusy is a kit root another process holds the lock of.
var ErrRootBusy = errors.New("the kit root is busy")

// renameKit moves a kit aside before it is removed; tests replace it.
var renameKit = os.Rename

// removeKit removes a kit directory that was moved aside; tests replace it.
var removeKit = os.RemoveAll

// lockOwner is the user id the root's lock file must belong to; tests replace it.
var lockOwner = os.Geteuid

// LockRoot takes root's lock, exclusive and without waiting: a root another holder has is
// ErrRootBusy. The lock file must be a regular file owned by the user running (the effective user
// id), or the root's lock is not ours and that is an error. release frees it.
func LockRoot(root string) (release func() error, err error) {
	path := filepath.Join(root, lockName)
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening the kit root's lock %s: %w", path, err)
	}
	if err := checkLockFile(fd, path); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		err = fmt.Errorf("locking the kit root %s: %w", root, err)
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = fmt.Errorf("%w: %s is locked by another process (a place or a prune is running); run it again when that ends", ErrRootBusy, root)
		}
		return nil, errors.Join(err, unix.Close(fd))
	}
	return func() error {
		return errors.Join(unix.Flock(fd, unix.LOCK_UN), unix.Close(fd))
	}, nil
}

// checkLockFile is nil when the open lock file is a regular file owned by this process's user.
func checkLockFile(fd int, path string) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return fmt.Errorf("looking at the kit root's lock file %s: %w", path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || int(st.Uid) != lockOwner() {
		return fmt.Errorf("the kit root's lock file %s is not ours: it must be a regular file owned by user %d", path, lockOwner())
	}
	return nil
}

// Plan is what pruning a kit root judged and did.
type Plan struct {
	Root     string
	Verdicts []Verdict
	// Removed is the kits actually removed, in the order they were.
	Removed []string
	// Cleaned is the leftovers of an earlier run that failed part way (".<kit>.removing"
	// directories) that this apply finished removing, before it judged.
	Cleaned []string
}

// Prune judges the kits of root, which must be an absolute path (it is cleaned). With apply false
// it only reads: nothing is locked or changed. With apply true it takes the root's lock first,
// finishes removing the leftovers of an earlier failed run, judges again under the lock (the
// verdict acted on is the one taken under the lock), then removes each Removable kit in name
// order (see removeOne). The first failure stops the run and is returned with the Plan so far. An
// error from the listing, the scan or the judgement removes nothing.
func Prune(root string, apply bool, scan func() ([]Use, error)) (plan Plan, err error) {
	if !filepath.IsAbs(root) {
		return plan, fmt.Errorf("the kit root %q must be an absolute path", root)
	}
	root = filepath.Clean(root)
	plan.Root = root
	if apply {
		release, lockErr := LockRoot(root)
		if lockErr != nil {
			return plan, lockErr
		}
		defer func() { err = errors.Join(err, release()) }()
		if plan.Cleaned, err = finishLeftovers(root); err != nil {
			return plan, err
		}
	}
	verdicts, err := judgeRoot(root, scan)
	if err != nil {
		return plan, err
	}
	plan.Verdicts = verdicts
	if !apply {
		return plan, nil
	}
	for _, v := range verdicts {
		if v.Keep != Removable {
			continue
		}
		if err := removeOne(root, v.Kit); err != nil {
			return plan, err
		}
		plan.Removed = append(plan.Removed, v.Kit)
	}
	return plan, nil
}

// removingName is the name a kit has while it is being removed: a dot name, which listKits never
// lists, so a kit half removed is never judged and never counted.
func removingName(kit string) string { return "." + kit + ".removing" }

// isLeftover is whether name is a removing name of some kit.
func isLeftover(name string) bool {
	kit, ok := strings.CutSuffix(strings.TrimPrefix(name, "."), ".removing")
	if !ok || !strings.HasPrefix(name, ".") {
		return false
	}
	_, err := paths.ParseDigest(kit)
	return err == nil
}

// finishLeftovers removes the ".<kit>.removing" directories an earlier failed apply left, and
// returns their names.
func finishLeftovers(root string) ([]string, error) {
	list, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("listing the kit root %s: %w", root, err)
	}
	var cleaned []string
	for _, e := range list {
		if !isLeftover(e.Name()) || !e.Type().IsDir() {
			continue
		}
		if err := finishLeftover(root, filepath.Join(root, e.Name())); err != nil {
			return cleaned, err
		}
		cleaned = append(cleaned, e.Name())
	}
	return cleaned, nil
}

// finishLeftover removes one leftover directory, after the same mount-point check a kit gets. A
// failure names the directory and what to do with it.
func finishLeftover(root, dir string) error {
	if err := sameDevice(root, dir); err != nil {
		return fmt.Errorf("not removing the leftover %s: %w; remove it by hand, then run the prune again", dir, err)
	}
	if err := removeKit(dir); err != nil {
		return fmt.Errorf("finishing the removal of the leftover %s: %w; remove it by hand, then run the prune again", dir, err)
	}
	return nil
}

// removeOne removes the kit: it looks at current, checks the kit is all on the root's device,
// renames the kit to its removing name, looks at current again (a link that now names the kit puts
// it back and is an error), and only then removes the renamed directory. The rename makes the
// kit's path vanish at once, so no one starts using it half removed; a removal that fails leaves
// the removing name for the next apply to finish.
func removeOne(root, kit string) error {
	if err := notCurrent(root, kit); err != nil {
		return err
	}
	dir := filepath.Join(root, kit)
	if err := sameDevice(root, dir); err != nil {
		return fmt.Errorf("not removing the kit %s: %w", kit, err)
	}
	moved := filepath.Join(root, removingName(kit))
	if err := renameKit(dir, moved); err != nil {
		return fmt.Errorf("moving the kit %s aside to remove it: %w", kit, err)
	}
	if err := notCurrent(root, kit); err != nil {
		if back := os.Rename(moved, dir); back != nil {
			return errors.Join(err, fmt.Errorf("putting the kit %s back: %w", kit, back))
		}
		return err
	}
	if err := removeKit(moved); err != nil {
		return fmt.Errorf("removing the kit %s (left as %s for the next apply): %w", kit, moved, err)
	}
	return nil
}

// notCurrent is nil when the root's current link does not name kit.
func notCurrent(root, kit string) error {
	cur, err := readCurrent(root)
	if err != nil {
		return fmt.Errorf("before removing the kit %s: %w", kit, err)
	}
	if cur == kit {
		return fmt.Errorf("not removing the kit %s: the root's current link now names it", kit)
	}
	return nil
}

// judgeRoot lists root's kits, reads its current link, scans for uses and judges.
func judgeRoot(root string, scan func() ([]Use, error)) ([]Verdict, error) {
	kits, err := listKits(root)
	if err != nil {
		return nil, err
	}
	cur, err := readCurrent(root)
	if err != nil {
		return nil, err
	}
	uses, err := scan()
	if err != nil {
		return nil, fmt.Errorf("looking for the processes using a kit: %w", err)
	}
	return Judge(kits, cur, uses)
}

// listKits is the kit directories of root: direct child directories whose name is a digest, never
// a link, a staging directory, a dot name or any other directory (a lost+found, a backup).
func listKits(root string) ([]Entry, error) {
	list, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("listing the kit root %s: %w", root, err)
	}
	var kits []Entry
	for _, e := range list {
		name := e.Name()
		if _, err := paths.ParseDigest(name); err != nil || !e.Type().IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, fmt.Errorf("looking at the kit %s: %w", name, err)
		}
		kits = append(kits, Entry{Name: name, Mod: info.ModTime()})
	}
	return kits, nil
}

// readCurrent is the kit root's current link's target, its last path element; "" when there is
// no link, which Judge refuses.
func readCurrent(root string) (string, error) {
	target, err := os.Readlink(filepath.Join(root, currentName))
	if err != nil {
		if fsx.Absent(err) {
			return "", nil
		}
		return "", fmt.Errorf("reading the kit root's current link: %w", err)
	}
	return filepath.Base(target), nil
}
