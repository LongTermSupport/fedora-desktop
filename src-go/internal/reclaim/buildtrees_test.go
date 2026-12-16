package reclaim

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cargoTag is the CACHEDIR.TAG cargo writes into a build tree.
const cargoTag = "Signature: 8a477f597d28d172789f06886806bc55\n"

// treeFixed is what buildTree writes besides the payload: the tag and an empty .rustc_info.json.
const treeFixed = int64(len(cargoTag)) + 2

// buildTree makes project/target a cargo build tree of exactly size bytes, last built ago before
// the world's clock, with a Cargo.toml beside it.
func (w *world) buildTree(project string, size int64, ago time.Duration) string {
	w.t.Helper()
	w.file(filepath.Join(project, "Cargo.toml"), "")
	target := filepath.Join(project, "target")
	w.file(filepath.Join(target, "CACHEDIR.TAG"), cargoTag)
	w.file(filepath.Join(target, ".rustc_info.json"), "{}")
	w.file(filepath.Join(target, "debug", "blob"), strings.Repeat("x", int(size-treeFixed)))
	w.touch(filepath.Join(target, ".rustc_info.json"), ago)
	return filepath.Join(w.home, target)
}

// touch sets a home file's modification time to ago before the world's clock.
func (w *world) touch(rel string, ago time.Duration) {
	w.t.Helper()
	when := w.now.Add(-ago)
	if err := os.Chtimes(filepath.Join(w.home, rel), when, when); err != nil {
		w.t.Fatal(err)
	}
}

func exists(t *testing.T, p string) bool {
	t.Helper()
	_, err := os.Lstat(p)
	if err == nil {
		return true
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return false
}

const day = 24 * time.Hour

// E31: every build tree is listed with its size and age, largest first; only the stale ones are
// offered, and a yes removes exactly those.
func TestBuildTreesListedAndOnlyStaleRemoved(t *testing.T) {
	w := newWorld(t)
	old := w.buildTree("src/old", 4096, 20*day)
	fresh := w.buildTree("src/fresh", 1024, 2*day)
	wt := w.buildTree("src/repo/.claude/worktrees/w1", 2048, 14*day)
	w.typed("11", "y", "q")
	wantCode(t, w.run(), term.ExitOK)
	home := w.home
	w.wantErr("reclaim › Rust build trees\n",
		"  Rust build trees under "+home+" (3, 7.0KB):\n",
		"     4.0KB  built 20d ago  "+old+" (stale)\n",
		"     2.0KB  built 14d ago  "+wt+" (stale)\n",
		"     1.0KB  built 2d ago  "+fresh+"\n",
		"  Remove the 2 stale build tree(s), 6.0KB? Each is rebuilt by that project's next cargo build. [y/N] ",
		"  Removed 2 build tree(s), 6.0KB freed.\n")
	if exists(t, old) || exists(t, wt) {
		t.Error("a stale build tree was kept")
	}
	if !exists(t, fresh) {
		t.Error("a recent build tree was removed")
	}
	if !exists(t, filepath.Join(home, "src/old/Cargo.toml")) {
		t.Error("the project beside the tree was touched")
	}
	if strings.Index(w.stderr.String(), old) > strings.Index(w.stderr.String(), wt) {
		t.Error("not listed largest first")
	}
}

// E31, E15: no is the default; nothing is removed.
func TestBuildTreesKeptOnNo(t *testing.T) {
	w := newWorld(t)
	old := w.buildTree("p", 4096, 30*day)
	w.typed("11", "", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Skipped.\n")
	if !exists(t, old) {
		t.Error("removed without a yes")
	}
}

// E31: a target that is not cargo's (no tag, a foreign tag, no Cargo.toml beside it) is never a
// build tree, and the excluded directories are not entered.
func TestOnlyCargoBuildTreesAreFound(t *testing.T) {
	w := newWorld(t)
	w.file("a/Cargo.toml", "")
	w.file("a/target/keep", "x")
	w.file("b/Cargo.toml", "")
	w.file("b/target/CACHEDIR.TAG", "Signature: 0000\n")
	w.file("c/target/CACHEDIR.TAG", cargoTag)
	for _, skipped := range []string{".cache/x", ".local/share/y", ".cargo/registry/z", "n/node_modules/q", "r/.git/s"} {
		w.buildTree(skipped, 4096, 30*day)
	}
	w.typed("11", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  No Rust build trees under " + w.home + ".\n")
	w.wantNoErr("Remove the")
}

// E31: a CACHEDIR.TAG that is a named pipe is never opened (the read would block for ever), and a
// Cargo.toml that is not a regular file is no manifest.
func TestNonRegularTagOrManifestIsNoTree(t *testing.T) {
	w := newWorld(t)
	w.file("pipe/Cargo.toml", "")
	w.dir("pipe/target")
	if err := syscall.Mkfifo(filepath.Join(w.home, "pipe/target/CACHEDIR.TAG"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.dir("dir/Cargo.toml")
	w.file("dir/target/CACHEDIR.TAG", cargoTag)
	w.typed("11", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  No Rust build trees under " + w.home + ".\n")
}

// E31: a build tree inside an ordinary target is still found, and the walk stops at a tree: one
// nested inside it is part of its size, never a second tree.
func TestBuildTreeUnderAPlainTargetIsFound(t *testing.T) {
	w := newWorld(t)
	w.file("target/notes", "x")
	inner := w.buildTree("target/proj", 2048, 15*day)
	w.buildTree("target/proj/target/debug/nested", 1024, 15*day)
	w.typed("11", "n", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Rust build trees under "+w.home+" (1, 3.0KB):\n", "     3.0KB  built 15d ago  "+inner+" (stale)\n")
}

// E31: without .rustc_info.json the age is the newest top-level entry's.
func TestBuildTreeAgeWithoutRustcInfo(t *testing.T) {
	w := newWorld(t)
	tree := w.buildTree("p", 4096, 40*day)
	if err := os.Remove(filepath.Join(tree, ".rustc_info.json")); err != nil {
		t.Fatal(err)
	}
	w.touch("p/target/CACHEDIR.TAG", 40*day)
	w.touch("p/target/debug", 3*day)
	w.typed("11", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("built 3d ago  " + tree + "\n")
	w.wantErr("  No build tree is stale (unbuilt for 14 days): nothing to remove.\n")
	w.wantNoErr("Remove the", "(stale)")
}

// E31: a tree that cannot be removed is named, the others are still removed, the freed size
// counts only what went, and the action fails.
func TestBuildTreeRemovalFailureFailsTheAction(t *testing.T) {
	w := newWorld(t)
	a := w.buildTree("a", 4096, 20*day)
	b := w.buildTree("b", 2048, 20*day)
	w.removeAll = func(p string) error {
		if p == a {
			return errors.New("busy")
		}
		return os.RemoveAll(p)
	}
	w.typed("11", "y", "q")
	wantCode(t, w.run(), term.ExitFailure)
	w.wantErr("could not remove "+a+": busy", "  Some build trees could not be removed.\n",
		"  Removed 1 build tree(s), 2.0KB freed.\n")
	if exists(t, b) {
		t.Error("the removable tree was kept")
	}
}

// E31, E30: a cancel stops the removal before the next tree.
func TestBuildTreeRemovalStopsOnCancel(t *testing.T) {
	w := newWorld(t)
	a := w.buildTree("a", 4096, 20*day)
	b := w.buildTree("b", 2048, 20*day)
	w.removeAll = func(p string) error {
		w.interrupt()
		return os.RemoveAll(p)
	}
	w.typed("11", "y", "q")
	wantCode(t, w.run(), term.ExitCancelled)
	w.wantErr("  The build trees are only partly removed: cancelled after 1 of 2.\n")
	if exists(t, a) || !exists(t, b) {
		t.Errorf("removed a=%v b=%v, want only the first", !exists(t, a), !exists(t, b))
	}
}

// E27: the safe sweep never offers build trees.
func TestSafeSweepLeavesBuildTrees(t *testing.T) {
	w := newWorld(t)
	w.buildTree("p", 4096, 30*day)
	w.typed("10", "n", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantNoErr("Looking for Rust build trees", "stale build tree")
}
