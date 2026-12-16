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
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/rclonecache"
)

// buildTree is one cargo build tree: its size and when it was last built (E31).
type buildTree struct {
	path  string
	size  int64
	built time.Time
}

const (
	// cargoSignature is the first line of the CACHEDIR.TAG cargo writes into a build tree.
	cargoSignature = "Signature: 8a477f597d28d172789f06886806bc55"
	// cargoTagMax bounds the tag read: cargo's is a few lines.
	cargoTagMax = 4096
	staleDays   = 14
	oneDay      = 24 * time.Hour
)

// buildTreeSkipped are the directories the walk never enters: version control, package and
// tool caches, and the user's data and container storage under .local.
var buildTreeSkipped = map[string]bool{
	".git": true, "node_modules": true, ".cache": true, ".cargo": true, ".rustup": true, ".local": true,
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
	w.trees = append(w.trees, measureTree(p, &w.f))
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

// measureTree sums a tree's regular files and reads when it was last built: the modification
// time of .rustc_info.json, which cargo rewrites on every build, else its newest top-level entry.
func measureTree(target string, f *found) buildTree {
	t := buildTree{path: target}
	walkErr := filepath.WalkDir(target, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			f.note(p, walkErr)
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			f.note(p, err)
			return nil
		}
		t.size += info.Size()
		return nil
	})
	if walkErr != nil {
		f.note(target, walkErr)
	}
	stamp := filepath.Join(target, ".rustc_info.json")
	info, err := os.Lstat(stamp)
	if err == nil {
		t.built = info.ModTime()
		return t
	}
	if !fsx.Absent(err) {
		f.note(stamp, err)
	}
	des, err := os.ReadDir(target)
	if err != nil {
		f.note(target, err)
		return t
	}
	for _, d := range des {
		info, err := d.Info()
		if err != nil {
			f.note(filepath.Join(target, d.Name()), err)
			continue
		}
		if info.ModTime().After(t.built) {
			t.built = info.ModTime()
		}
	}
	return t
}

// buildTrees is E31.
func (r *run) buildTrees(ctx context.Context) bool {
	r.info("  Looking for Rust build trees under " + r.home + " (staying on one filesystem)…")
	trees, f, err := findBuildTrees(r.home)
	if err != nil {
		r.errLine("  Could not scan " + r.home + ": " + err.Error())
		return false
	}
	if f.unreadable > 0 {
		r.warn(fmt.Sprintf("  %d entries could not be read (first: %s)", f.unreadable, f.first))
	}
	if len(trees) == 0 {
		r.okLine("  No Rust build trees under " + r.home + ".")
		return true
	}
	var total, staleSize int64
	for _, t := range trees {
		total += t.size
	}
	r.info(fmt.Sprintf("  Rust build trees under %s (%d, %s):", r.home, len(trees), rclonecache.IEC(total)))
	now := r.env.Now()
	var stale []buildTree
	for _, t := range trees {
		days := max(int64(now.Sub(t.built)/oneDay), 0)
		line := fmt.Sprintf("  %8s  built %dd ago  %s", rclonecache.IEC(t.size), days, t.path)
		if days >= staleDays {
			line += " (stale)"
			stale = append(stale, t)
			staleSize += t.size
		}
		r.say(line)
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

// removeTrees removes each tree as the user, naming every one it could not remove; a cancel stops
// it before the next tree (E30). The size it reports freed counts only the trees removed.
func (r *run) removeTrees(ctx context.Context, trees []buildTree) bool {
	var freed int64
	removed := 0
	done := true
	for i, t := range trees {
		if ctx.Err() != nil {
			r.errLine(fmt.Sprintf("  The build trees are only partly removed: cancelled after %d of %d.", i, len(trees)))
			return false
		}
		if err := r.env.RemoveAll(t.path); err != nil {
			r.failf("could not remove %s: %v", t.path, err)
			done = false
			continue
		}
		freed += t.size
		removed++
	}
	if !done {
		r.errLine("  Some build trees could not be removed.")
	}
	r.okLine(fmt.Sprintf("  Removed %d build tree(s), %s freed.", removed, rclonecache.IEC(freed)))
	return done
}
