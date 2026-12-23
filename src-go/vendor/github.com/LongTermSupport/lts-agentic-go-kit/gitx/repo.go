package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// Which repository a git works in is the checkout's to say as much as its config is: core.worktree
// (a relative value resolves from .git, so ../../.ssh reaches the home folder), core.bare, and a
// .git that is a link or a gitfile ("gitdir: <anywhere>") each send status, add and commit to
// another directory, whose files then land in objects the container reads. So no git this package starts finds its repository itself: repo is found here, by Lstat,
// and command pins it with GIT_DIR and GIT_WORK_TREE, which git ranks above core.worktree and
// every .git file, and with core.worktree and core.bare in the command scope.
//
// A .git directory redirects as well from inside: a commondir file
// (absolute, or relative to .git) sends refs and objects to another repository, so add and
// commit landed on its branch; refs, objects or HEAD as links into another repository do the
// same past every pin; and alternates read another repository's objects. So command pins
// GIT_COMMON_DIR as well, and pinned walks the git directory before any git runs there
// (linkFreeGitDir): every entry a directory or a regular file, no commondir or alternates, and
// a bound on its size and depth, refused past it rather than read for ever.
//
// The git directory is named with a trailing "/.", so a .git swapped for a gitfile after it was
// judged is no repository to git at all. A .git swapped for a link to another of the host's
// repositories in that window, or a link planted inside it after the walk, is not closed: git
// would write the pinned work tree's files into that repository's objects and branch (no file of
// it reaches the checkout); it is the residual.

// repo is where one git runs: the directory it starts in, and the git directory, common
// directory and work tree it is pinned to. A repo with no gitDir is no repository (nowhere).
// Only pinned makes one with a git directory.
type repo struct{ dir, gitDir, commonDir, workTree string }

// nowhere is a git that needs no repository (ls-remote of a URL, clone): it starts in / and
// finds none, so no checkout's config is read.
var nowhere = repo{dir: string(filepath.Separator)}

// ErrRepositoryRedirect is a checkout whose .git sends git to another directory; errors.Is
// matches every such refusal.
var ErrRepositoryRedirect = errors.New("the checkout's .git points somewhere else")

// gitEntry is the name git looks for in a work tree.
const gitEntry = ".git"

// pinnedDirSuffix makes a git directory path name a directory only.
const pinnedDirSuffix = string(filepath.Separator) + "."

// gitfileMax is the most of a gitfile, or a linked worktree's commondir or gitdir file, read.
const gitfileMax = 4096

// gitDirMaxEntries and gitDirMaxDepth bound the walk of a git directory (linkFreeGitDir): a
// repository past either is refused (git gc packs loose objects), never walked for ever.
const (
	gitDirMaxEntries = 500_000
	gitDirMaxDepth   = 16
)

// redirectFiles are the files of a git directory (relative to it) that send git to another
// repository's refs or objects. A linked worktree's own commondir sits deeper, in
// worktrees/<name>, and is proved by linkedGitDir.
var redirectFiles = []string{"commondir", "objects/info/alternates", "objects/info/http-alternates"}

// pinned is the repository git starting in dir works in: gitDir inside the common directory
// common, and workTree; refused unless common is link-free and redirects nowhere
// (linkFreeGitDir), unless walked names common as it is now (walkedAlready). A common directory
// that does not exist is left for git to refuse.
func pinned(dir, gitDir, common, workTree, walked string) (repo, error) {
	already, err := walkedAlready(common, walked)
	if err != nil {
		return repo{}, err
	}
	if !already {
		if err := linkFreeGitDir(common); err != nil {
			return repo{}, err
		}
	}
	return repo{dir: dir, gitDir: gitDir + pinnedDirSuffix, commonDir: common + pinnedDirSuffix, workTree: workTree}, nil
}

// A shell prompt draw runs about six gits in one directory, and each walked the git directory
// again, up to gitDirMaxEntries entries. So the prompt walks once per draw
// (PromptWalked) and passes the walked directory's identity to the rest of the draw's gits, which
// skip the walk when the directory is still the same one (same device and inode, same path). A
// link planted inside it after the walk is the residual the walk already has (above); the draw
// makes that window the length of one prompt, not one git. A .git renamed away and another put
// in its place is another inode, and is walked.

// dirIdentity names the directory at path as it is now: device, inode and path; "" when path is
// not there or not a directory; a path that cannot be looked at is an error.
func dirIdentity(path string) (string, error) {
	info, err := os.Lstat(path)
	if fsx.Absent(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("looking at the git directory %s: %w", path, err)
	}
	if !info.IsDir() {
		return "", nil
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", nil
	}
	return fmt.Sprintf("%d:%d:%s", st.Dev, st.Ino, path), nil
}

// walkedAlready is whether walked names the directory common as it is now.
func walkedAlready(common, walked string) (bool, error) {
	if walked == "" {
		return false, nil
	}
	now, err := dirIdentity(common)
	return err == nil && walked == now, err
}

// linkFreeGitDir walks the git directory dir, bounded, and refuses any entry that is not a
// directory or a regular file (a link to another repository's refs or objects, a FIFO git
// would wait on), any of redirectFiles, and a directory past gitDirMaxEntries or
// gitDirMaxDepth. A dir that does not exist passes: git refuses it itself.
func linkFreeGitDir(dir string) error { return linkFreeGitDirUpTo(dir, gitDirMaxEntries) }

// linkFreeGitDirUpTo is linkFreeGitDir with the most entries it walks given, so a test can hold the
// bound without writing half a million files.
func linkFreeGitDirUpTo(dir string, maxEntries int) error {
	refuse := func(why string, args ...any) error {
		return fmt.Errorf("%w: the git directory %s %s; the host's git will not run there (a container that mounts the checkout can write it)",
			ErrRepositoryRedirect, dir, fmt.Sprintf(why, args...))
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	entries := 0
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return walkError(dir, path, d, err)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		entries++
		switch {
		case entries > maxEntries:
			return refuse("holds over %d entries (run git gc there)", maxEntries)
		case rel != "." && strings.Count(rel, string(filepath.Separator)) >= gitDirMaxDepth:
			return refuse("is deeper than %d levels at %s", gitDirMaxDepth, rel)
		case !d.IsDir() && !d.Type().IsRegular():
			return refuse("holds %s, a %s, which git would follow or wait on", rel, d.Type())
		case slices.Contains(redirectFiles, filepath.ToSlash(rel)):
			return refuse("holds %s, which sends git to another repository", rel)
		}
		return nil
	})
}

// walkError is the walk's answer to an entry it could not read. A git running beside it removes
// temporary objects, lock files and its own scratch directories between the directory read and
// the entry's check; an entry that is gone holds nothing git could follow, so the walk passes
// over it (a directory's rest is skipped). The git directory itself gone, or any other error, is
// a failure.
func walkError(dir, path string, d fs.DirEntry, err error) error {
	if path != dir && errors.Is(err, fs.ErrNotExist) {
		if d != nil && d.IsDir() {
			return fs.SkipDir
		}
		return nil
	}
	return fmt.Errorf("walking the git directory %s: %w", dir, err)
}

// within is the repository whose work tree holds dir, found as git finds it (the nearest
// directory upward with a .git), but by this package. A dir in no repository is pinned to its
// own .git, so git refuses it as it would (not a git repository). "" is the working directory.
func within(dir string) (repo, error) {
	return withinWalked(dir, "")
}

// withinWalked is within, with walked the identity of a git directory walked earlier in the same
// shell prompt draw (PromptWalked): that directory, if it is still the same one, is not walked
// again.
func withinWalked(dir, walked string) (repo, error) {
	start, err := resolved(dir)
	if err != nil {
		return repo{}, err
	}
	ceilings := ceilingDirs()
	for top := start; ; top = filepath.Dir(top) {
		r, found, err := repoAt(start, top, walked)
		if err != nil || found {
			return r, err
		}
		if top == filepath.Dir(top) || slices.Contains(ceilings, filepath.Dir(top)) {
			gitDir := filepath.Join(start, gitEntry)
			return pinned(start, gitDir, gitDir, start, "")
		}
	}
}

// ceilingDirs is GIT_CEILING_DIRECTORIES as git reads it: the absolute entries, link-free, that
// the search upward never enters (nor anything above them); the starting directory is always
// searched. A relative entry is ignored, as git ignores it.
func ceilingDirs() []string {
	var dirs []string
	for _, entry := range filepath.SplitList(os.Getenv("GIT_CEILING_DIRECTORIES")) {
		if !filepath.IsAbs(entry) {
			continue
		}
		dir := filepath.Clean(entry)
		if linkFree, err := filepath.EvalSymlinks(dir); err == nil {
			dir = linkFree
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

// exactly is the repository whose work tree is dir itself, never one above it: the verbs that
// write (init, config, add, commit) and the status that decides a commit, so a .git removed from
// dir cannot send them to a repository further up.
func exactly(dir string) (repo, error) {
	top, err := resolved(dir)
	if err != nil {
		return repo{}, err
	}
	r, found, err := repoAt(top, top, "")
	if err != nil || found {
		return r, err
	}
	gitDir := filepath.Join(top, gitEntry)
	return pinned(top, gitDir, gitDir, top, "")
}

// resolved is dir absolute with its links resolved, as git names a top level. A directory that
// does not exist is left as named, for git to refuse.
func resolved(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("the directory %q: %w", dir, err)
	}
	linkFree, err := filepath.EvalSymlinks(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return abs, nil
	}
	if err != nil {
		return "", fmt.Errorf("the directory %s: %w", abs, err)
	}
	return linkFree, nil
}

// repoAt is the repository whose work tree is top, git starting in dir: found is false when top
// has no .git. A .git that is a directory is the repository; a gitfile is one only when it is a
// linked worktree git made (linkedGitDir); a link or anything else is refused.
func repoAt(dir, top, walked string) (repo, bool, error) {
	entry := filepath.Join(top, gitEntry)
	info, err := os.Lstat(entry)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return repo{}, false, nil
	case err != nil:
		return repo{}, false, err
	case info.IsDir():
		r, err := pinned(dir, entry, entry, top, walked)
		return r, err == nil, err
	case info.Mode().IsRegular():
		gitDir, common, err := linkedGitDir(top)
		if err != nil {
			return repo{}, false, err
		}
		r, err := pinned(dir, gitDir, common, top, walked)
		return r, err == nil, err
	}
	return repo{}, false, fmt.Errorf("%w: %s is a %s, and git would follow it to another directory; the host's git runs only in a .git directory or a linked worktree git made",
		ErrRepositoryRedirect, entry, info.Mode().Type())
}

// linkedGitDir is the git directory of the linked worktree at top, proved as git made it: top's
// gitfile names <common>/worktrees/<name>, a directory, whose gitdir file names top's .git back
// and whose commondir names <common>. The back link sits in the main repository's .git, so a
// container that writes only top cannot point the gitfile at a repository it cannot write.
func linkedGitDir(top string) (gitDir, common string, err error) {
	refuse := func(why string, args ...any) (string, string, error) {
		return "", "", fmt.Errorf("%w: %s/.git is a gitfile that is not a linked worktree git made (%s); the host's git will not follow it",
			ErrRepositoryRedirect, top, fmt.Sprintf(why, args...))
	}
	text, err := readSmall(top, gitEntry)
	if err != nil {
		return "", "", err
	}
	named, ok := strings.CutPrefix(strings.TrimRight(text, "\n"), "gitdir: ")
	if !ok || named == "" || strings.ContainsAny(named, "\n\x00") {
		return refuse("it does not hold one gitdir line")
	}
	if !filepath.IsAbs(named) {
		named = filepath.Join(top, named)
	}
	gitDir, err = filepath.EvalSymlinks(filepath.Clean(named))
	if err != nil {
		return refuse("its gitdir %s: %v", named, err)
	}
	common = filepath.Dir(filepath.Dir(gitDir))
	if filepath.Base(filepath.Dir(gitDir)) != "worktrees" {
		return refuse("its gitdir %s is not in a repository's worktrees directory", gitDir)
	}
	info, err := os.Lstat(common)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return refuse("its repository %s could not be looked at: %v", common, err)
	}
	if err != nil || !info.IsDir() {
		return refuse("its repository %s is not a directory", common)
	}
	back, err := readSmall(gitDir, "gitdir")
	if err != nil {
		return refuse("%v", err)
	}
	same, err := samePath(strings.TrimRight(back, "\n"), filepath.Join(top, gitEntry), gitDir)
	if err != nil {
		return refuse("%s/gitdir: %v", gitDir, err)
	}
	if !same {
		return refuse("%s/gitdir names %q, not this worktree", gitDir, strings.TrimSpace(back))
	}
	commonText, err := readSmall(gitDir, "commondir")
	if err != nil {
		return refuse("%v", err)
	}
	same, err = samePath(strings.TrimRight(commonText, "\n"), common, gitDir)
	if err != nil {
		return refuse("%s/commondir: %v", gitDir, err)
	}
	if !same {
		return refuse("%s/commondir names %q, not %s", gitDir, strings.TrimSpace(commonText), common)
	}
	return gitDir, common, nil
}

// samePath is whether named (relative to base when not absolute) resolves to the same file as want.
// A path nothing is at is not the same file; one that cannot be looked at is an error.
func samePath(named, want, base string) (bool, error) {
	if named == "" || strings.ContainsAny(named, "\n\x00") {
		return false, nil
	}
	if !filepath.IsAbs(named) {
		named = filepath.Join(base, named)
	}
	a, err := os.Stat(named)
	if err != nil {
		return false, absentOrError(err, named)
	}
	b, err := os.Stat(want)
	if err != nil {
		return false, absentOrError(err, want)
	}
	return os.SameFile(a, b), nil
}

// absentOrError is nil for a path that is not there and the failure to look otherwise.
func absentOrError(err error, path string) error {
	if fsx.Absent(err) {
		return nil
	}
	return fmt.Errorf("%s could not be looked at: %w", path, err)
}

// readSmall is the text of name, a regular file in dir of at most gitfileMax bytes, opened
// without following a link and without waiting on a FIFO.
func readSmall(dir, name string) (text string, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := fsx.OpenRegularIn(root, name)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	data, err := io.ReadAll(io.LimitReader(f, gitfileMax+1))
	if err != nil {
		return "", err
	}
	if len(data) > gitfileMax || bytes.IndexByte(data, 0) >= 0 {
		return "", fmt.Errorf("%s/%s is over %d bytes or not text", dir, name, gitfileMax)
	}
	return string(data), nil
}
