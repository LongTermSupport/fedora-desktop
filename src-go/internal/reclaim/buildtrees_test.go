package reclaim

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"golang.org/x/sys/unix"
)

// cargoTag is the CACHEDIR.TAG cargo writes into a build tree.
const cargoTag = "Signature: 8a477f597d28d172789f06886806bc55\n"

// treeFixed is what buildTree writes besides the payload: the tag and an empty .rustc_info.json.
const treeFixed = int64(len(cargoTag)) + 2

const day = 24 * time.Hour

// buildTree makes project/target a cargo build tree of exactly size bytes, every entry of it last
// changed ago before the world's clock, with a Cargo.toml beside it.
func (w *world) buildTree(project string, size int64, ago time.Duration) string {
	w.t.Helper()
	w.file(filepath.Join(project, "Cargo.toml"), "")
	target := filepath.Join(project, "target")
	w.file(filepath.Join(target, "CACHEDIR.TAG"), cargoTag)
	w.file(filepath.Join(target, ".rustc_info.json"), "{}")
	w.file(filepath.Join(target, "debug", "blob"), strings.Repeat("x", int(size-treeFixed)))
	w.age(target, ago)
	return filepath.Join(w.home, target)
}

// age sets every entry under the home's rel, rel included, to ago before the world's clock.
func (w *world) age(rel string, ago time.Duration) {
	w.t.Helper()
	when := w.now.Add(-ago)
	root, err := os.OpenRoot(filepath.Join(w.home, rel))
	if err != nil {
		w.t.Fatal(err)
	}
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		return root.Chtimes(p, when, when)
	})
	if err = errors.Join(err, root.Close()); err != nil {
		w.t.Fatal(err)
	}
}

// touch sets one home entry's modification time to ago before the world's clock.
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

// stepTTY is a terminal that hands out one line per read, running a line's hook just before it
// is read: the moment the run asks the question that line answers.
type stepTTY struct {
	lines []string
	hooks map[int]func()
	next  int
}

func (s *stepTTY) Read(p []byte) (int, error) {
	if s.next >= len(s.lines) {
		return 0, io.EOF
	}
	if hook := s.hooks[s.next]; hook != nil {
		hook()
	}
	n := copy(p, s.lines[s.next]+"\n")
	s.next++
	return n, nil
}

func (s *stepTTY) Close() error { return nil }

// holdLock takes the flock cargo takes on a build directory's .cargo-lock, until the test ends.
func holdLock(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
}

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
// build tree, and the excluded directories are not entered at any depth.
func TestOnlyCargoBuildTreesAreFound(t *testing.T) {
	w := newWorld(t)
	w.file("a/Cargo.toml", "")
	w.file("a/target/keep", "x")
	w.file("b/Cargo.toml", "")
	w.file("b/target/CACHEDIR.TAG", "Signature: 0000\n")
	w.file("c/target/CACHEDIR.TAG", cargoTag)
	w.file("d/Cargo.toml", "")
	w.file("d/target/CACHEDIR.TAG", cargoTag+strings.Repeat("#", 5000))
	skipped := []string{".cache/x", ".local/share/y", ".cargo/registry/z", "n/node_modules/q", "r/.git/s", "deep/er/.cache/t"}
	for _, s := range skipped {
		w.buildTree(s, 4096, 30*day)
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

// E31: a tree reached only through a symlink is not found, and removing a tree removes a symlink
// inside it, never what it points to.
func TestSymlinksAreNotFollowed(t *testing.T) {
	w := newWorld(t)
	outside := t.TempDir()
	other := filepath.Join(outside, "proj")
	if err := os.MkdirAll(filepath.Join(other, "target"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"Cargo.toml": "", "target/CACHEDIR.TAG": cargoTag} {
		if err := os.WriteFile(filepath.Join(other, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(other, filepath.Join(w.home, "linked")); err != nil {
		t.Fatal(err)
	}
	tree := w.buildTree("p", 4096, 30*day)
	precious := filepath.Join(outside, "precious")
	if err := os.WriteFile(precious, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tree, "debug", "out")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	old := unix.NsecToTimeval(w.now.Add(-30 * day).UnixNano())
	if err := unix.Lutimes(link, []unix.Timeval{old, old}); err != nil {
		t.Fatal(err)
	}
	w.age("p/target", 30*day)
	w.typed("11", "y", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Rust build trees under "+w.home+" (1, ", "  Removed 1 build tree(s)")
	w.wantNoErr("linked")
	if exists(t, tree) || !exists(t, precious) || !exists(t, filepath.Join(other, "target")) {
		t.Error("a symlink was followed")
	}
}

// E31: a build tree inside an ordinary target is still found, and the walk stops at a tree: one
// nested inside it is part of its size, never a second tree.
func TestBuildTreeUnderAPlainTargetIsFound(t *testing.T) {
	w := newWorld(t)
	w.file("target/notes", "x")
	inner := w.buildTree("target/proj", 2048, 15*day)
	w.buildTree("target/proj/target/debug/nested", 1024, 15*day)
	w.age("target/proj/target", 15*day)
	w.typed("11", "n", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Rust build trees under "+w.home+" (1, 3.0KB):\n", "     3.0KB  built 15d ago  "+inner+" (stale)\n")
}

// E31: the last build is the newest entry anywhere in the tree, not .rustc_info.json, which
// cargo rewrites only when the toolchain changes: a tree built 3 days ago is not stale.
func TestAgeIsTheNewestEntry(t *testing.T) {
	w := newWorld(t)
	tree := w.buildTree("p", 4096, 40*day)
	w.touch("p/target/debug/blob", 3*day)
	w.typed("11", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("built 3d ago  " + tree + "\n")
	w.wantErr("  No build tree is stale (unbuilt for 14 days): nothing to remove.\n")
	w.wantNoErr("Remove the", "(stale)")
}

// E31: a tree whose entries could not all be read has no known age and is never offered.
func TestUnreadableTreeIsNeverOffered(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	w := newWorld(t)
	w.buildTree("p", 4096, 40*day)
	locked := filepath.Join(w.home, "p/target/debug")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(locked, openDir); err != nil {
			t.Error(err)
		}
	})
	w.typed("11", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("(not offered: 1 entries could not be read)\n",
		"  No build tree is stale (unbuilt for 14 days): nothing to remove.\n")
}

// E31: a tree built between the list and the yes is measured again and kept.
func TestTreeBuiltSinceTheListIsKept(t *testing.T) {
	w := newWorld(t)
	a := w.buildTree("a", 4096, 20*day)
	b := w.buildTree("b", 2048, 20*day)
	w.ttyIn = &stepTTY{lines: []string{"11", "y", "q"}, hooks: map[int]func(){1: func() { w.touch("a/target/debug/blob", 0) }}}
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Kept "+a+": it changed since the list was shown.\n", "  Removed 1 build tree(s), 2.0KB freed.\n")
	if !exists(t, a) || exists(t, b) {
		t.Errorf("a kept=%v b removed=%v, want both", exists(t, a), !exists(t, b))
	}
}

// E31: a tree cargo holds the lock of is kept; the others are still removed.
func TestTreeCargoIsBuildingInIsKept(t *testing.T) {
	w := newWorld(t)
	a := w.buildTree("a", 4096, 20*day)
	b := w.buildTree("b", 2048, 20*day)
	holdLock(t, filepath.Join(a, "debug", ".cargo-lock"))
	w.age("a/target", 20*day)
	w.typed("11", "y", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Kept "+a+": cargo is building in it.\n", "  Removed 1 build tree(s), 2.0KB freed.\n")
	if !exists(t, a) || exists(t, b) {
		t.Errorf("a kept=%v b removed=%v, want both", exists(t, a), !exists(t, b))
	}
}

// E31: an unheld lock, or a .cargo-lock that is not a regular file, keeps nothing.
func TestUnheldLockKeepsNothing(t *testing.T) {
	w := newWorld(t)
	a := w.buildTree("a", 4096, 20*day)
	w.file("a/target/debug/.cargo-lock", "")
	w.dir("a/target/release/.cargo-lock")
	w.age("a/target", 20*day)
	w.typed("11", "y", "q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr("  Removed 1 build tree(s)")
	if exists(t, a) {
		t.Error("kept with no lock held")
	}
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

// E31a: reclaim build-trees lists on stdout, asks nothing and removes nothing.
func TestBuildTreesSubcommandListsOnly(t *testing.T) {
	w := newWorld(t)
	old := w.buildTree("old", 4096, 20*day)
	w.buildTree("fresh", 1024, 2*day)
	w.noTTY = true
	wantCode(t, w.run("build-trees"), term.ExitOK)
	w.wantOut("  Rust build trees under "+w.home+" (2, 5.0KB):\n",
		"     4.0KB  built 20d ago  "+old+" (stale)\n",
		"  Stale: 1 tree(s), 4.0KB.\n")
	if !exists(t, old) {
		t.Error("the listing removed a tree")
	}
	if strings.Contains(w.stderr.String(), old) {
		t.Error("the listing went to stderr")
	}

	w = newWorld(t)
	wantCode(t, w.run("build-trees"), term.ExitOK)
	w.wantOut("  No Rust build trees under " + w.home + ".\n")
}
