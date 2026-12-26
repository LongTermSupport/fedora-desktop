// Package disktriage is the disk-triage command (issue #664): what holds a dev VM's disk, grouped
// by habit, each item with the one command that reclaims it, or the reason it is kept. A habit
// offers a command only for what it can prove safe to remove. Every git question goes through the
// kit's gitx, so each refusal is tested against a fake.
package disktriage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
	"github.com/LongTermSupport/lts-agentic-go-kit/shellword"
)

// Git is the part of gitx the worktree habit uses.
type Git interface {
	hostgit.TopLeveler
	Worktrees(ctx context.Context, dir string) ([]gitx.Worktree, error)
	BranchesMergedInto(ctx context.Context, dir, ref string) ([]string, error)
	Dirty(ctx context.Context, dir string) (bool, error)
	ListFiles(ctx context.Context, dir string) ([]string, error)
	RemoveWorktree(ctx context.Context, dir, worktree string) error
}

// Disk opens the directory of a worktree for reading; an unreadable one is an error.
type Disk func(dir string) (fs.FS, error)

// Worktree is one linked git worktree and what may be done with it: Reclaim is the command that
// removes it, set only when Refusal is empty.
type Worktree struct {
	Path, Branch, Refusal, Reclaim string
}

// cacheTagSignature starts the CACHEDIR.TAG of a directory its tool can rebuild
// (https://bford.info/cachedir/).
var cacheTagSignature = []byte("Signature: 8a477f597d28d172789f06886806bc55")

// Worktrees judges every linked worktree of the repository at repo. The main checkout is never
// listed. A worktree is reclaimable only when it is unlocked, on a branch merged into base, has no
// change git counts, and every file git ignores in it is provably regenerable: removing a
// worktree deletes those ignored files with it, so a handover note or env file under an ignored
// path keeps the worktree. A repo that is not the top level of its work tree is refused: git would
// list, and a reclaim would remove, the worktrees of the repository around it.
func Worktrees(ctx context.Context, g Git, disk Disk, repo, base string) ([]Worktree, error) {
	if err := hostgit.CheckTop(ctx, g, repo); err != nil {
		return nil, err
	}
	trees, err := g.Worktrees(ctx, repo)
	if err != nil {
		return nil, err
	}
	mergedNames, err := g.BranchesMergedInto(ctx, repo, base)
	if err != nil {
		return nil, err
	}
	merged := map[string]bool{}
	for _, name := range mergedNames {
		merged[name] = true
	}
	var out []Worktree
	for i, t := range trees {
		if i == 0 || t.Bare {
			continue
		}
		why, err := refusal(ctx, g, disk, repo, t, base, merged)
		if err != nil {
			return nil, err
		}
		if why == "" && strings.ContainsFunc(t.Path, unicode.IsControl) {
			why = "the path holds a control character; name it by hand"
		}
		w := Worktree{Path: t.Path, Branch: t.Branch, Refusal: why}
		if why == "" {
			w.Reclaim = shellword.Join([]string{"git", "-C", repo, "worktree", "remove", t.Path})
		}
		out = append(out, w)
	}
	return out, nil
}

// printable is s as the report shows it: unchanged unless it holds a control character, then
// Go-quoted, so a terminal never acts on a newline, a carriage return or an escape sequence in it.
func printable(s string) string {
	if strings.ContainsFunc(s, unicode.IsControl) {
		return strconv.Quote(s)
	}
	return s
}

// directoryGone is whether dir no longer exists: git still lists such a worktree (prunable) but
// cannot look at it. Any other trouble opening it is not "gone": git is asked, and its error stands.
func directoryGone(disk Disk, dir string) bool {
	fsys, err := disk(dir)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	_, err = fs.Stat(fsys, ".")
	return errors.Is(err, fs.ErrNotExist)
}

// refusal is why a worktree is kept, or "" when removing it loses nothing.
func refusal(ctx context.Context, g Git, disk Disk, repo string, t gitx.Worktree, base string, merged map[string]bool) (string, error) {
	switch {
	case t.Locked && t.LockReason != "":
		return "locked: " + t.LockReason, nil
	case t.Locked:
		return "locked", nil
	case t.Detached || t.Branch == "":
		return "detached HEAD: no branch records its work", nil
	case !merged[t.Branch]:
		return fmt.Sprintf("branch %s is not merged into %s", t.Branch, base), nil
	}
	if directoryGone(disk, t.Path) {
		return "its directory is gone; " + shellword.Join([]string{"git", "-C", repo, "worktree", "prune"}) + " clears the record", nil
	}
	dirty, err := dirtyAtTop(ctx, g, t.Path)
	var notTop *hostgit.NotTopError
	if errors.As(err, &notTop) {
		return notTop.Error(), nil
	}
	if err != nil {
		return "", err
	}
	if dirty {
		return "uncommitted changes", nil
	}
	return ignoredNotRegenerable(ctx, g, disk, t.Path)
}

// dirtyAtTop is whether the work tree at dir has a change git counts, asked only once git answers
// for dir itself: one that lost its .git is answered for by the checkout around it.
func dirtyAtTop(ctx context.Context, g Git, dir string) (bool, error) {
	if err := hostgit.CheckTop(ctx, g, dir); err != nil {
		return false, err
	}
	return g.Dirty(ctx, dir)
}

// ignoredNotRegenerable names the first file git ignores in the worktree that is not provably
// regenerable, or "" when there is none. The ignored files are the files on disk that git
// neither tracks nor shows as untracked.
func ignoredNotRegenerable(ctx context.Context, g Git, disk Disk, dir string) (string, error) {
	known, err := g.ListFiles(ctx, dir)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	for _, f := range known {
		seen[f] = true
	}
	root, err := disk(dir)
	if err != nil {
		return "", err
	}
	tagged := map[string]bool{}
	var ignored []string
	walkErr := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p == ".git":
			return fs.SkipDir
		case d.IsDir():
			return nil
		}
		if d.Type().IsRegular() && path.Base(p) == "CACHEDIR.TAG" {
			body, readErr := fs.ReadFile(root, p)
			if readErr != nil {
				return readErr
			}
			if bytes.HasPrefix(body, cacheTagSignature) {
				tagged[path.Dir(p)] = true
			}
		}
		if !seen[p] {
			ignored = append(ignored, p)
		}
		return nil
	})
	if walkErr != nil {
		return "", fmt.Errorf("read worktree %s: %w", dir, walkErr)
	}
	for _, p := range ignored {
		if !regenerable(p, tagged) {
			return "holds an ignored file that is not provably regenerable: " + p, nil
		}
	}
	return "", nil
}

// regenerable is a file under a directory its tool tagged as a cache, or under __pycache__.
func regenerable(p string, tagged map[string]bool) bool {
	for dir := path.Dir(p); ; dir = path.Dir(dir) {
		if tagged[dir] || path.Base(dir) == "__pycache__" {
			return true
		}
		if dir == "." {
			return false
		}
	}
}
