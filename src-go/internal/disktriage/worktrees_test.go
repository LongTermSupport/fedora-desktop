package disktriage

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
)

// fakeGit answers the questions the worktree habit asks, from tables.
type fakeGit struct {
	top      string            // the top level git names; "" is the directory asked about
	tops     map[string]string // the top level git names for one directory, before top
	trees    []gitx.Worktree
	merged   []string
	dirty    map[string]bool
	dirtyErr map[string]error    // git cannot look at the directory (it is gone)
	files    map[string][]string // the files git shows (tracked, or untracked and not ignored)
	baseErr  error
	removeBy map[string]error
	removed  []string
}

func (f *fakeGit) TopLevel(_ context.Context, dir string) (string, error) {
	return cmp.Or(f.tops[dir], f.top, dir), nil
}

func (f *fakeGit) Worktrees(context.Context, string) ([]gitx.Worktree, error) { return f.trees, nil }

func (f *fakeGit) BranchesMergedInto(context.Context, string, string) ([]string, error) {
	return f.merged, f.baseErr
}

func (f *fakeGit) Dirty(_ context.Context, dir string) (bool, error) {
	return f.dirty[dir], f.dirtyErr[dir]
}

func (f *fakeGit) ListFiles(_ context.Context, dir string) ([]string, error) {
	return f.files[dir], nil
}

func (f *fakeGit) RemoveWorktree(_ context.Context, _, worktree string) error {
	if err := f.removeBy[worktree]; err != nil {
		return err
	}
	f.removed = append(f.removed, worktree)
	return nil
}

const cargoTag = "Signature: 8a477f597d28d172789f06886806bc55\n# a cache directory\n"

func diskOf(m fstest.MapFS) Disk {
	return func(dir string) (fs.FS, error) { return fs.Sub(m, strings.TrimPrefix(dir, "/")) }
}

// world is a repository with one worktree per way of being kept or reclaimed.
func world() (*fakeGit, Disk) {
	g := &fakeGit{
		trees: []gitx.Worktree{
			{Path: "/r", Branch: "F44"},
			{Path: "/r/clean", Branch: "done"},
			{Path: "/r/dirty", Branch: "done2"},
			{Path: "/r/unmerged", Branch: "wip"},
			{Path: "/r/detached", Detached: true},
			{Path: "/r/locked", Branch: "done3", Locked: true, LockReason: "in use"},
			{Path: "/r/keepsake", Branch: "done4"},
			{Path: "/r/built", Branch: "done5"},
		},
		merged: []string{"F44", "done", "done2", "done3", "done4", "done5"},
		dirty:  map[string]bool{"/r/dirty": true},
		files: map[string][]string{
			"/r/clean":    {"a.go"},
			"/r/keepsake": {"a.go"},
			"/r/built":    {"a.go", "sub/b.go"},
		},
	}
	m := fstest.MapFS{}
	for name, body := range map[string]string{
		"r/clean/a.go":                       "x",
		"r/clean/.git":                       "gitdir: elsewhere",
		"r/dirty/a.go":                       "x",
		"r/keepsake/a.go":                    "x",
		"r/keepsake/HANDOVER.md":             "a draft nobody committed",
		"r/built/a.go":                       "x",
		"r/built/sub/b.go":                   "x",
		"r/built/target/CACHEDIR.TAG":        cargoTag,
		"r/built/target/debug/obj":           "o",
		"r/built/sub/__pycache__/b.pyc":      "c",
		"r/built/.ruff_cache/CACHEDIR.TAG":   cargoTag,
		"r/built/.ruff_cache/0.1/some-entry": "e",
	} {
		m[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return g, diskOf(m)
}

func judged(t *testing.T, g Git, disk Disk) map[string]Worktree {
	t.Helper()
	got, err := Worktrees(context.Background(), g, disk, "/r", "origin/HEAD")
	if err != nil {
		t.Fatalf("Worktrees: %v", err)
	}
	byPath := map[string]Worktree{}
	for _, w := range got {
		byPath[w.Path] = w
	}
	return byPath
}

func TestTheMainCheckoutIsNeverListed(t *testing.T) {
	g, disk := world()
	main, listed := judged(t, g, disk)["/r"]
	if listed {
		t.Fatalf("the main checkout was listed: %+v", main)
	}
}

func TestWorktreeRefusals(t *testing.T) {
	g, disk := world()
	got := judged(t, g, disk)
	for path, want := range map[string]string{
		"/r/dirty":    "uncommitted changes",
		"/r/unmerged": "branch wip is not merged into origin/HEAD",
		"/r/detached": "detached HEAD",
		"/r/locked":   "locked: in use",
		"/r/keepsake": "HANDOVER.md",
	} {
		w, listed := got[path]
		if !listed {
			t.Errorf("%s not listed", path)
			continue
		}
		if !strings.Contains(w.Refusal, want) {
			t.Errorf("%s: refusal %q does not mention %q", path, w.Refusal, want)
		}
		if w.Reclaim != "" {
			t.Errorf("%s is refused yet offers %q", path, w.Reclaim)
		}
	}
}

func TestACleanMergedWorktreeIsOfferedForRemoval(t *testing.T) {
	g, disk := world()
	w := judged(t, g, disk)["/r/clean"]
	if w.Refusal != "" {
		t.Fatalf("refused: %s", w.Refusal)
	}
	if w.Reclaim != "git -C /r worktree remove /r/clean" {
		t.Errorf("reclaim = %q", w.Reclaim)
	}
}

// The reclaim command is shown to a person who may paste it into a shell, so a path with a space,
// a glob character or a quote must come out quoted: unquoted, the pasted command names other paths.
func TestTheReclaimCommandQuotesEveryPathItNames(t *testing.T) {
	for path, want := range map[string]string{
		"/r/with space": "git -C /r worktree remove '/r/with space'",
		"/r/glob*":      "git -C /r worktree remove '/r/glob*'",
		"/r/it's":       `git -C /r worktree remove '/r/it'\''s'`,
	} {
		g := &fakeGit{
			trees:  []gitx.Worktree{{Path: "/r", Branch: "F44"}, {Path: path, Branch: "done"}},
			merged: []string{"F44", "done"},
			files:  map[string][]string{path: {"a.go"}},
		}
		disk := diskOf(fstest.MapFS{strings.TrimPrefix(path, "/") + "/a.go": &fstest.MapFile{Data: []byte("x")}})
		if got := judged(t, g, disk)[path]; got.Reclaim != want {
			t.Errorf("%s: reclaim = %q, want %q", path, got.Reclaim, want)
		}
	}
	g, disk := world()
	if got := judged(t, g, disk)["/r/clean"].Reclaim; got != "git -C /r worktree remove /r/clean" {
		t.Errorf("a plain path must stay unquoted: %q", got)
	}
}

// The repository word is shown as well as the path, and a path can hold shell syntax: both come
// out as one inert word each.
func TestTheReclaimCommandQuotesTheRepositoryAndShellSyntax(t *testing.T) {
	for _, c := range []struct{ repo, path, want string }{
		{"/my repo", "/r/clean", "git -C '/my repo' worktree remove /r/clean"},
		{"/r", "/r/$(touch x)", "git -C /r worktree remove '/r/$(touch x)'"},
		{"/r", "/r/`id`", "git -C /r worktree remove '/r/`id`'"},
		{"/r", "/r/a;b", "git -C /r worktree remove '/r/a;b'"},
		{"-x", "/r/clean", "git -C -x worktree remove /r/clean"},
	} {
		g := &fakeGit{
			trees:  []gitx.Worktree{{Path: c.repo, Branch: "F44"}, {Path: c.path, Branch: "done"}},
			merged: []string{"F44", "done"},
			files:  map[string][]string{c.path: {"a.go"}},
		}
		disk := diskOf(fstest.MapFS{strings.TrimPrefix(c.path, "/") + "/a.go": &fstest.MapFile{Data: []byte("x")}})
		got, err := Worktrees(context.Background(), g, disk, c.repo, "origin/HEAD")
		if err != nil || len(got) != 1 {
			t.Fatalf("%q: %v, %d worktrees", c.path, err, len(got))
		}
		if got[0].Reclaim != c.want {
			t.Errorf("repo %q path %q: reclaim = %q, want %q", c.repo, c.path, got[0].Reclaim, c.want)
		}
	}
}

// A control character survives single quotes: a carriage return or an escape sequence makes the
// printed line differ from what a terminal shows, and an escape byte can end a bracketed paste
// early. Such a path is never offered as a command.
func TestAPathWithAControlCharacterIsNeverOfferedAsACommand(t *testing.T) {
	for _, path := range []string{"/r/new\nline", "/r/cr\rback", "/r/esc\x1b[201~x"} {
		g := &fakeGit{
			trees:  []gitx.Worktree{{Path: "/r", Branch: "F44"}, {Path: path, Branch: "done"}},
			merged: []string{"F44", "done"},
			files:  map[string][]string{path: {"a.go"}},
		}
		disk := diskOf(fstest.MapFS{strings.TrimPrefix(path, "/") + "/a.go": &fstest.MapFile{Data: []byte("x")}})
		w := judged(t, g, disk)[path]
		if w.Reclaim != "" || !strings.Contains(w.Refusal, "control character") {
			t.Errorf("%q: reclaim %q, refusal %q", path, w.Reclaim, w.Refusal)
		}
	}
}

// printable is a path as the report shows it: unchanged unless it holds a control character,
// then Go-quoted, so the terminal never acts on it.
func TestPrintableEscapesOnlyControlCharacters(t *testing.T) {
	if got := printable("/r/with space"); got != "/r/with space" {
		t.Errorf("a plain path changed: %q", got)
	}
	if got := printable("/r/a\nb\x1b"); got != `"/r/a\nb\x1b"` {
		t.Errorf("printable = %q", got)
	}
}

// A worktree whose directory was deleted is still listed by git (prunable). git cannot look at it,
// but that one record must not fail the whole run: it is kept, with the verb that clears it, and
// the others are still judged.
func TestAWorktreeWhoseDirectoryIsGoneIsKeptAndTheRestStillJudged(t *testing.T) {
	g, disk := world()
	g.trees = append(g.trees, gitx.Worktree{Path: "/r/gone", Branch: "done6"})
	g.merged = append(g.merged, "done6")
	g.dirtyErr = map[string]error{"/r/gone": errors.New("git status: no such directory")}
	got := judged(t, g, disk)
	w, ok := got["/r/gone"]
	if !ok || w.Reclaim != "" || !strings.Contains(w.Refusal, "git -C /r worktree prune") {
		t.Fatalf("gone worktree: %+v", w)
	}
	if got["/r/clean"].Reclaim == "" {
		t.Errorf("the other worktrees were not judged: %+v", got["/r/clean"])
	}
}

// That a directory is gone is asked of the disk, before git is asked anything about it: git's own
// failure there can have another cause, and an answer from git would not bring the directory back.
func TestAGoneDirectoryIsReadFromTheDiskNotFromGitsFailure(t *testing.T) {
	g, disk := world()
	g.trees = append(g.trees, gitx.Worktree{Path: "/r/gone", Branch: "done6"})
	g.merged = append(g.merged, "done6")
	w, ok := judged(t, g, disk)["/r/gone"]
	if !ok || w.Reclaim != "" || !strings.Contains(w.Refusal, "its directory is gone") {
		t.Fatalf("gone worktree: %+v", w)
	}
}

// A locked worktree is named locked before git is asked about its directory: git worktree prune
// skips a locked one, so advice to prune it would do nothing.
func TestALockedWorktreeWhoseDirectoryIsGoneIsNamedLockedWithNoPruneAdvice(t *testing.T) {
	g, disk := world()
	g.trees = append(g.trees, gitx.Worktree{Path: "/r/lockgone", Branch: "done7", Locked: true})
	g.merged = append(g.merged, "done7")
	g.dirtyErr = map[string]error{"/r/lockgone": errors.New("no such directory")}
	w := judged(t, g, disk)["/r/lockgone"]
	if w.Refusal != "locked" || strings.Contains(w.Refusal, "prune") || w.Reclaim != "" {
		t.Errorf("locked gone worktree: %+v", w)
	}
}

// directoryGone against the real file system, the way the command opens a directory
// (os.DirFS): only a path that does not exist is gone.
func TestDirectoryGoneOnTheRealFileSystem(t *testing.T) {
	root := t.TempDir()
	present := filepath.Join(root, "present")
	file := filepath.Join(root, "file")
	for _, err := range []error{
		os.Mkdir(present, 0o755),
		os.WriteFile(file, []byte("x"), 0o600),
		os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(root, "dangling")),
		os.Symlink(present, filepath.Join(root, "livelink")),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	realDisk := func(dir string) (fs.FS, error) { return os.DirFS(dir), nil }
	for path, want := range map[string]bool{
		filepath.Join(root, "missing"):           true,  // never existed or deleted
		present:                                  false, // there: git's own failure stands
		filepath.Join(root, "dangling"):          true,  // a link to nothing: its contents are unreachable
		filepath.Join(root, "livelink"):          false, // a link to a present directory
		filepath.Join(file, "inside"):            false, // a path component is a file (ENOTDIR): not "gone"
		filepath.Join(root, "missing", "deeper"): true,
	} {
		if got := directoryGone(realDisk, path); got != want {
			t.Errorf("directoryGone(%s) = %v, want %v", strings.TrimPrefix(path, root), got, want)
		}
	}
}

// A directory that cannot be examined for any reason but being absent is not "gone": the run fails
// with git's error rather than keep a worktree it could not look at.
func TestDirectoryGoneIsFalseWhenTheStatFailsForAnotherReason(t *testing.T) {
	denied := func(string) (fs.FS, error) { return statFails{err: fs.ErrPermission}, nil }
	if directoryGone(denied, "/r/x") {
		t.Error("a permission failure was read as a deleted directory")
	}
	if directoryGone(func(string) (fs.FS, error) { return nil, fs.ErrPermission }, "/r/x") {
		t.Error("a failure to open was read as a deleted directory")
	}
}

// statFails is a file system whose every question fails with err.
type statFails struct{ err error }

func (s statFails) Open(string) (fs.File, error) { return nil, s.err }

// A git failure on a directory that is there is a real error, never read as "gone".
func TestAGitFailureOnAPresentDirectoryStillFailsTheRun(t *testing.T) {
	g, disk := world()
	g.dirtyErr = map[string]error{"/r/clean": errors.New("git broke")}
	if _, err := Worktrees(context.Background(), g, disk, "/r", "origin/HEAD"); err == nil || !strings.Contains(err.Error(), "git broke") {
		t.Fatalf("err = %v, want the git failure", err)
	}
}

func TestIgnoredFilesProvenRegenerableDoNotKeepAWorktree(t *testing.T) {
	g, disk := world()
	w := judged(t, g, disk)["/r/built"]
	if w.Refusal != "" {
		t.Fatalf("a cargo target, a __pycache__ and a ruff cache are regenerable, yet: %s", w.Refusal)
	}
}

func TestATargetDirectoryWithoutTheCacheTagIsNotProvenRegenerable(t *testing.T) {
	g := &fakeGit{
		trees:  []gitx.Worktree{{Path: "/r", Branch: "F44"}, {Path: "/r/built", Branch: "done"}},
		merged: []string{"done"},
		files:  map[string][]string{"/r/built": {"a.go"}},
	}
	disk := diskOf(fstest.MapFS{
		"r/built/a.go":             {Data: []byte("x")},
		"r/built/target/notes.txt": {Data: []byte("mine")},
	})
	w := judged(t, g, disk)["/r/built"]
	if !strings.Contains(w.Refusal, "target/notes.txt") {
		t.Fatalf("refusal = %q, want it to name target/notes.txt", w.Refusal)
	}
}

func TestAWorktreeDirectoryThatCannotBeReadIsAnErrorNotASafeWorktree(t *testing.T) {
	g, disk := world()
	denied := func(dir string) (fs.FS, error) {
		if dir == "/r/clean" {
			return statFails{err: fs.ErrPermission}, nil
		}
		return disk(dir)
	}
	got, err := Worktrees(context.Background(), g, denied, "/r", "origin/HEAD")
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("a worktree whose directory cannot be read was judged: %+v, %v", got, err)
	}
}

func TestABaseThatDoesNotResolveIsAnErrorNotNothingMerged(t *testing.T) {
	g, disk := world()
	g.baseErr = errors.New("ref does not resolve")
	got, err := Worktrees(context.Background(), g, disk, "/r", "origin/HEAD")
	if err == nil {
		t.Fatalf("an unresolvable base read as nothing merged: %+v", got)
	}
}

// A directory inside another repository names that repository's worktrees: nothing is listed, so
// nothing of it can be reclaimed.
func TestWorktreesRefusesADirectoryThatIsNotTheTopLevel(t *testing.T) {
	g := &fakeGit{top: t.TempDir(), trees: []gitx.Worktree{{Path: "/main"}, {Path: "/w", Branch: "b"}}, merged: []string{"b"}}
	got, err := Worktrees(t.Context(), g, nil, t.TempDir(), "origin/HEAD")
	var notTop *hostgit.NotTopError
	if !errors.As(err, &notTop) || got != nil {
		t.Fatalf("got %v, err %v", got, err)
	}
}

// A worktree directory that lost its own .git is answered for by the checkout around it: that
// checkout's clean state says nothing about the files here, so the worktree is kept.
func TestAWorktreeAnsweredForByAnotherCheckoutIsKept(t *testing.T) {
	outer, inner := t.TempDir(), t.TempDir()
	g := &fakeGit{
		tops:   map[string]string{inner: outer},
		trees:  []gitx.Worktree{{Path: "/r", Branch: "F44"}, {Path: inner, Branch: "done"}},
		merged: []string{"done"},
	}
	empty := func(string) (fs.FS, error) { return fstest.MapFS{}, nil }
	w := judged(t, g, empty)[inner]
	if w.Reclaim != "" || !strings.Contains(w.Refusal, "not the top level of its work tree") || !strings.Contains(w.Refusal, outer) {
		t.Fatalf("worktree judged by the checkout around it: %+v", w)
	}
}
