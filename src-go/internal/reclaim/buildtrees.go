package reclaim

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/rclonecache"
)

// buildTree is one cargo build tree as last measured (E31): its size, the newest modification
// time of anything in it, how many of its entries could not be read, whether a filesystem is
// mounted inside it, and the device of the walk that found it.
type buildTree struct {
	path       string
	size       int64
	built      time.Time
	unreadable int
	mounted    bool
	dev        uint64
}

const (
	// cargoSignature is the first line of the CACHEDIR.TAG cargo writes into a build tree.
	cargoSignature = "Signature: 8a477f597d28d172789f06886806bc55"
	// cargoTagMax bounds the tag read: cargo's is a few lines.
	cargoTagMax = 4096
	staleDays   = 14
	oneDay      = 24 * time.Hour
	// cargoLock is the file cargo flocks in a build directory while it builds there.
	cargoLock = ".cargo-lock"
)

// buildTreeSkipped are the directories the walk never enters: version control, package and
// tool caches, and the user's data and container storage under .local.
var buildTreeSkipped = map[string]bool{
	".git": true, "node_modules": true, ".cache": true, ".cargo": true, ".rustup": true, ".local": true,
}

// days is how many whole days before now the tree was last built.
func (t buildTree) days(now time.Time) int64 {
	return max(int64(now.Sub(t.built)/oneDay), 0)
}

// offered is whether the tree may be offered for removal: stale, and fully measured.
func (t buildTree) offered(now time.Time) bool {
	return !t.mounted && t.unreadable == 0 && t.days(now) >= staleDays
}

// line is the tree's listing line with its one mark (E31).
func (t buildTree) line(now time.Time) string {
	line := fmt.Sprintf("  %8s  built %dd ago  %s", rclonecache.IEC(t.size), t.days(now), t.path)
	switch {
	case t.mounted:
		return line + " (not offered: holds another filesystem)"
	case t.unreadable > 0:
		return line + fmt.Sprintf(" (not offered: %d entries could not be read)", t.unreadable)
	case t.days(now) >= staleDays:
		return line + " (stale)"
	}
	return line
}

// findBuildTrees is E31's walk: every cargo build tree under dir, never following a symlink,
// leaving dir's filesystem or entering a skipped directory, and never descending into a tree.
func findBuildTrees(dir string) ([]buildTree, found, error) {
	root, err := os.Lstat(dir)
	if err != nil {
		return nil, found{}, fmt.Errorf("lstat: %w", err)
	}
	rootDev, ok := device(root)
	if !ok {
		return nil, found{}, errors.New("its device cannot be read")
	}
	w := treeWalk{rootDev: rootDev}
	walkErr := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			w.f.note(p, walkErr)
			return nil
		}
		if !d.IsDir() || p == dir {
			return nil
		}
		return w.visit(p, d)
	})
	if walkErr != nil {
		return nil, found{}, fmt.Errorf("walk: %w", walkErr)
	}
	slices.SortFunc(w.trees, bySizeThenPath)
	return w.trees, w.f, nil
}

// treeWalk is what findBuildTrees has seen so far.
type treeWalk struct {
	rootDev uint64
	trees   []buildTree
	f       found
}

// visit is whether the walk goes into directory p, recording it when it is a build tree.
func (w *treeWalk) visit(p string, d fs.DirEntry) error {
	if buildTreeSkipped[d.Name()] {
		return filepath.SkipDir
	}
	if err := w.f.enter(p, d, false, w.rootDev); err != nil {
		return err
	}
	if d.Name() != "target" {
		return nil
	}
	isTree, err := isBuildTree(p)
	if err != nil {
		w.f.note(p, err)
		return nil
	}
	if !isTree {
		return nil
	}
	w.trees = append(w.trees, measureTree(p, w.rootDev))
	return filepath.SkipDir
}

// bySizeThenPath orders trees largest first, equal sizes by path.
func bySizeThenPath(a, b buildTree) int {
	if a.size != b.size {
		if a.size > b.size {
			return -1
		}
		return 1
	}
	return strings.Compare(a.path, b.path)
}

// isBuildTree is whether target holds cargo's CACHEDIR.TAG and has a Cargo.toml beside it.
// Neither file is followed through a symlink, and the tag is read only when it is a small regular
// file: a named pipe would block the read for ever. A file that is missing is no tree; one that
// could not be looked at is an error.
func isBuildTree(target string) (bool, error) {
	manifest, err := os.Lstat(filepath.Join(filepath.Dir(target), "Cargo.toml"))
	if fsx.Absent(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat: %w", err)
	}
	if !manifest.Mode().IsRegular() {
		return false, nil
	}
	tag := filepath.Join(target, "CACHEDIR.TAG")
	info, err := os.Lstat(tag)
	if fsx.Absent(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > cargoTagMax {
		return false, nil
	}
	data, err := os.ReadFile(tag)
	if err != nil {
		return false, fmt.Errorf("read: %w", err)
	}
	first := strings.SplitN(string(data), "\n", 2)[0]
	return strings.TrimSuffix(first, "\r") == cargoSignature, nil
}

// measureTree walks one tree, never following a symlink or entering a filesystem mounted inside
// it: it sums the regular files and takes the newest modification time of any entry, since cargo
// rewrites fingerprint and output files on every build (its .rustc_info.json only when the
// toolchain changes). Entries it could not read are counted; the tree is then not fully measured.
func measureTree(target string, dev uint64) buildTree {
	t := buildTree{path: target, dev: dev}
	walkErr := filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return t.miss(walkErr)
		}
		info, err := d.Info()
		if err != nil {
			return t.miss(err)
		}
		if d.IsDir() && p != target {
			entryDev, ok := device(info)
			if !ok {
				t.unreadable++
				return filepath.SkipDir
			}
			if entryDev != dev {
				t.mounted = true
				return filepath.SkipDir
			}
		}
		if info.ModTime().After(t.built) {
			t.built = info.ModTime()
		}
		if d.Type().IsRegular() {
			t.size += info.Size()
		}
		return nil
	})
	if walkErr != nil {
		t.unreadable++
	}
	return t
}

// miss counts an entry the measure could not read and lets the walk go on: the error itself is
// not shown, only the count on the tree's line (E31).
func (t *buildTree) miss(err error) error {
	if err != nil {
		t.unreadable++
	}
	return nil
}

// cargoBuilding is whether cargo holds the lock of one of the tree's build directories: a
// .cargo-lock regular file in a top-level directory whose flock another process holds.
func cargoBuilding(target string) (bool, error) {
	des, err := os.ReadDir(target)
	if err != nil {
		return false, fmt.Errorf("read: %w", err)
	}
	for _, d := range des {
		if !d.IsDir() {
			continue
		}
		held, err := lockHeld(filepath.Join(target, d.Name(), cargoLock))
		if err != nil || held {
			return held, err
		}
	}
	return false, nil
}

// lockHeld asks for lock's flock without waiting: refused is held by another process, granted is
// released at once. A lock that is missing or not a regular file is not held.
func lockHeld(lock string) (bool, error) {
	info, err := os.Lstat(lock)
	if fsx.Absent(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lstat: %w", err)
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	f, err := os.Open(lock)
	if err != nil {
		return false, fmt.Errorf("open: %w", err)
	}
	held := false
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	switch {
	case errors.Is(err, syscall.EWOULDBLOCK):
		held, err = true, nil
	case err != nil:
		err = fmt.Errorf("flock: %w", err)
	default:
		if uerr := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); uerr != nil {
			err = fmt.Errorf("unlock: %w", uerr)
		}
	}
	return held, errors.Join(err, f.Close())
}

// scanTrees finds the build trees under the home, saying on stderr the entries it could not read.
func (r *run) scanTrees() ([]buildTree, bool) {
	trees, f, err := findBuildTrees(r.home)
	if err != nil {
		r.errLine("  Could not scan " + r.home + ": " + err.Error())
		return nil, false
	}
	if f.unreadable > 0 {
		r.warn(fmt.Sprintf("  %d entries could not be read (first: %s)", f.unreadable, f.first))
	}
	return trees, true
}

// listTrees writes E31's listing through emit and returns the trees it offers and their size.
func (r *run) listTrees(trees []buildTree, emit func(string)) ([]buildTree, int64) {
	if len(trees) == 0 {
		emit("  No Rust build trees under " + r.home + ".")
		return nil, 0
	}
	var total, staleSize int64
	for _, t := range trees {
		total += t.size
	}
	emit(fmt.Sprintf("  Rust build trees under %s (%d, %s):", r.home, len(trees), rclonecache.IEC(total)))
	now := r.env.Now()
	var stale []buildTree
	for _, t := range trees {
		emit(t.line(now))
		if t.offered(now) {
			stale = append(stale, t)
			staleSize += t.size
		}
	}
	return stale, staleSize
}

// buildTrees is E31, the menu action.
func (r *run) buildTrees(ctx context.Context) bool {
	r.info("  Looking for Rust build trees under " + r.home + " (staying on one filesystem)…")
	trees, ok := r.scanTrees()
	if !ok {
		return false
	}
	stale, staleSize := r.listTrees(trees, r.say)
	if len(trees) == 0 {
		return true
	}
	if len(stale) == 0 {
		r.okLine(fmt.Sprintf("  No build tree is stale (unbuilt for %d days): nothing to remove.", staleDays))
		return true
	}
	question := fmt.Sprintf("  Remove the %d stale build tree(s), %s? Each is rebuilt by that project's next cargo build.",
		len(stale), rclonecache.IEC(staleSize))
	if !r.confirm(ctx, question) {
		r.say("  Skipped.")
		return true
	}
	return r.removeTrees(ctx, stale)
}

// buildTreesReport is E31a: the listing on stdout, nothing asked or removed.
func (r *run) buildTreesReport() term.ExitCode {
	trees, ok := r.scanTrees()
	if !ok {
		return term.ExitFailure
	}
	emit := func(s string) { r.out.Print(r.env.Stdout, s+"\n") }
	stale, staleSize := r.listTrees(trees, emit)
	if len(trees) > 0 {
		emit(fmt.Sprintf("  Stale: %d tree(s), %s.", len(stale), rclonecache.IEC(staleSize)))
	}
	return term.ExitOK
}

// removeTrees removes each tree as the user after measuring it again and asking cargo's lock,
// keeping one that changed since the list or that cargo is building in; a cancel stops it before
// the next tree (E30). The size it reports freed counts only the trees removed.
func (r *run) removeTrees(ctx context.Context, trees []buildTree) bool {
	var freed int64
	removed := 0
	done := true
	for i, t := range trees {
		if ctx.Err() != nil {
			r.errLine(fmt.Sprintf("  The build trees are only partly removed: cancelled after %d of %d.", i, len(trees)))
			return false
		}
		again := measureTree(t.path, t.dev)
		if !again.offered(r.env.Now()) {
			r.warn("  Kept " + t.path + ": it changed since the list was shown.")
			continue
		}
		building, err := cargoBuilding(t.path)
		if err != nil {
			r.failf("could not ask cargo's lock in %s: %v", t.path, err)
			done = false
			continue
		}
		if building {
			r.warn("  Kept " + t.path + ": cargo is building in it.")
			continue
		}
		if err := r.env.RemoveAll(t.path); err != nil {
			r.failf("could not remove %s: %v", t.path, err)
			done = false
			continue
		}
		freed += again.size
		removed++
	}
	if !done {
		r.errLine("  Some build trees could not be removed.")
	}
	r.okLine(fmt.Sprintf("  Removed %d build tree(s), %s freed.", removed, rclonecache.IEC(freed)))
	return done
}
