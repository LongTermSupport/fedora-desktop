package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
)

// Which repository a git works in is the checkout's to say as much as its config is: core.worktree
// (a relative value resolves from .git, so ../../.ssh reaches the home folder), core.bare, and a
// .git that is a link or a gitfile ("gitdir: <anywhere>") each send status, add and commit to
// another directory, whose files then land in objects the container reads (Plan 00266 review 3,
// B1). So no git this package starts finds its repository itself: repo is found here, by Lstat,
// and command pins it with GIT_DIR and GIT_WORK_TREE, which git ranks above core.worktree and
// every .git file, and with core.worktree and core.bare in the command scope.
//
// The git directory is named with a trailing "/.", so a .git swapped for a gitfile after it was
// judged is no repository to git at all. A .git swapped for a link to another of the host's
// repositories in that window is not closed: git would write the pinned work tree's files into
// that repository's objects and branch (no file of it reaches the checkout); it is the residual.

// repo is where one git runs: the directory it starts in, and the git directory and work tree
// it is pinned to. A repo with no gitDir is no repository (nowhere).
type repo struct{ dir, gitDir, workTree string }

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

// within is the repository whose work tree holds dir, found as git finds it (the nearest
// directory upward with a .git), but by this package. A dir in no repository is pinned to its
// own .git, so git refuses it as it would (not a git repository). "" is the working directory.
func within(dir string) (repo, error) {
	start, err := resolved(dir)
	if err != nil {
		return repo{}, err
	}
	for top := start; ; top = filepath.Dir(top) {
		r, found, err := repoAt(start, top)
		if err != nil || found {
			return r, err
		}
		if top == filepath.Dir(top) {
			return repo{dir: start, gitDir: filepath.Join(start, gitEntry) + pinnedDirSuffix, workTree: start}, nil
		}
	}
}

// exactly is the repository whose work tree is dir itself, never one above it: the verbs that
// write (init, config, add, commit) and the status that decides a commit, so a .git removed from
// dir cannot send them to a repository further up.
func exactly(dir string) (repo, error) {
	top, err := resolved(dir)
	if err != nil {
		return repo{}, err
	}
	r, found, err := repoAt(top, top)
	if err != nil || found {
		return r, err
	}
	return repo{dir: top, gitDir: filepath.Join(top, gitEntry), workTree: top}, nil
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
func repoAt(dir, top string) (repo, bool, error) {
	entry := filepath.Join(top, gitEntry)
	info, err := os.Lstat(entry)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return repo{}, false, nil
	case err != nil:
		return repo{}, false, err
	case info.IsDir():
		return repo{dir: dir, gitDir: entry + pinnedDirSuffix, workTree: top}, true, nil
	case info.Mode().IsRegular():
		gitDir, err := linkedGitDir(top)
		if err != nil {
			return repo{}, false, err
		}
		return repo{dir: dir, gitDir: gitDir + pinnedDirSuffix, workTree: top}, true, nil
	}
	return repo{}, false, fmt.Errorf("%w: %s is a %s, and git would follow it to another directory; the host's git runs only in a .git directory or a linked worktree git made",
		ErrRepositoryRedirect, entry, info.Mode().Type())
}

// linkedGitDir is the git directory of the linked worktree at top, proved as git made it: top's
// gitfile names <common>/worktrees/<name>, a directory, whose gitdir file names top's .git back
// and whose commondir names <common>. The back link sits in the main repository's .git, so a
// container that writes only top cannot point the gitfile at a repository it cannot write.
func linkedGitDir(top string) (string, error) {
	refuse := func(why string, args ...any) (string, error) {
		return "", fmt.Errorf("%w: %s/.git is a gitfile that is not a linked worktree git made (%s); the host's git will not follow it",
			ErrRepositoryRedirect, top, fmt.Sprintf(why, args...))
	}
	text, err := readSmall(top, gitEntry)
	if err != nil {
		return "", err
	}
	named, ok := strings.CutPrefix(strings.TrimRight(text, "\n"), "gitdir: ")
	if !ok || named == "" || strings.ContainsAny(named, "\n\x00") {
		return refuse("it does not hold one gitdir line")
	}
	if !filepath.IsAbs(named) {
		named = filepath.Join(top, named)
	}
	gitDir, err := filepath.EvalSymlinks(filepath.Clean(named))
	if err != nil {
		return refuse("its gitdir %s: %v", named, err)
	}
	common := filepath.Dir(filepath.Dir(gitDir))
	if filepath.Base(filepath.Dir(gitDir)) != "worktrees" {
		return refuse("its gitdir %s is not in a repository's worktrees directory", gitDir)
	}
	if info, err := os.Lstat(common); err != nil || !info.IsDir() {
		return refuse("its repository %s is not a directory", common)
	}
	back, err := readSmall(gitDir, "gitdir")
	if err != nil {
		return refuse("%v", err)
	}
	if !samePath(strings.TrimRight(back, "\n"), filepath.Join(top, gitEntry), gitDir) {
		return refuse("%s/gitdir names %q, not this worktree", gitDir, strings.TrimSpace(back))
	}
	commonText, err := readSmall(gitDir, "commondir")
	if err != nil {
		return refuse("%v", err)
	}
	if !samePath(strings.TrimRight(commonText, "\n"), common, gitDir) {
		return refuse("%s/commondir names %q, not %s", gitDir, strings.TrimSpace(commonText), common)
	}
	return gitDir, nil
}

// samePath is whether named (relative to base when not absolute) resolves to the same file as want.
func samePath(named, want, base string) bool {
	if named == "" || strings.ContainsAny(named, "\n\x00") {
		return false
	}
	if !filepath.IsAbs(named) {
		named = filepath.Join(base, named)
	}
	a, errA := os.Stat(named)
	b, errB := os.Stat(want)
	return errA == nil && errB == nil && os.SameFile(a, b)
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
