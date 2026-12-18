package gitx

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// The worktree questions and the one removal: which worktrees a repository has, which local
// branches a ref already holds, and taking a worktree away. Each reads git's answer strictly: a
// listing it cannot read is an error, never a worktree taken for a clean, unlocked one. The removal
// is never forced: a worktree with changes, or one locked, is refused with an error naming why.
// The worktree verbs run after the checkout's own config has been checked, as every verb that can
// start a program does.

// Worktree is one entry of git worktree list.
type Worktree struct {
	// Path is the worktree's directory as git prints it, links resolved.
	Path string
	// Branch is the local branch checked out, short name; "" for a detached HEAD or a bare entry.
	Branch string
	// Detached is a HEAD that names a commit, no branch.
	Detached bool
	// Bare is the repository's own entry when it has no work tree.
	Bare bool
	// Locked is a worktree git will not prune or remove; LockReason is why, when it was given.
	Locked     bool
	LockReason string
}

// ErrWorktreeDirty is a worktree holding changes (tracked or untracked) a removal would lose;
// errors.Is matches RemoveWorktree's refusal.
var ErrWorktreeDirty = errors.New("the worktree has changes")

// ErrWorktreeLocked is a locked worktree; errors.Is matches RemoveWorktree's refusal.
var ErrWorktreeLocked = errors.New("the worktree is locked")

// ErrWorktreeMain is the repository's main worktree, which is not removed as a linked one is.
var ErrWorktreeMain = errors.New("the main worktree is not removed")

// ErrWorktreeUnknown is a path that is not one of the repository's worktrees, or not a path git
// prints (absolute).
var ErrWorktreeUnknown = errors.New("not a worktree of this repository")

// branchPrefix is how git names a local branch in full.
const branchPrefix = "refs/heads/"

// recordEnd is the empty attribute that ends a record in git worktree list --porcelain -z.
const recordEnd = "\x00\x00"

// Worktrees is every worktree of the repository holding dir, the main one first, as git worktree
// list --porcelain reports them. It needs git 2.36 or newer, the first whose worktree list takes
// -z; an older git refuses the flag with its own usage error.
func (g *Git) Worktrees(ctx context.Context, dir string) ([]Worktree, error) {
	res, err := g.checkedRun(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(string(res.Stdout))
}

// parseWorktrees reads the -z porcelain listing: NUL-ended attributes, an empty one ending each
// record, so a path with a newline in it is one path. An attribute it does not know is an error.
func parseWorktrees(out string) ([]Worktree, error) {
	body, ok := strings.CutSuffix(out, recordEnd)
	if !ok {
		return nil, fmt.Errorf("git worktree list printed %q, which does not end its last record", out)
	}
	var all []Worktree
	for record := range strings.SplitSeq(body, recordEnd) {
		w, err := parseWorktree(record)
		if err != nil {
			return nil, err
		}
		all = append(all, w)
	}
	return all, nil
}

func parseWorktree(record string) (Worktree, error) {
	var w Worktree
	for attr := range strings.SplitSeq(record, "\x00") {
		key, value := attr, ""
		if space := strings.IndexByte(attr, ' '); space >= 0 {
			key, value = attr[:space], attr[space+1:]
		}
		switch key {
		case "worktree":
			w.Path = value
		case "branch":
			name, ok := strings.CutPrefix(value, branchPrefix)
			if !ok || name == "" {
				return Worktree{}, fmt.Errorf("git worktree list printed the branch %q, not a local one", value)
			}
			w.Branch = name
		case "detached":
			w.Detached = true
		case "bare":
			w.Bare = true
		case "locked":
			w.Locked, w.LockReason = true, value
		case "HEAD", "prunable":
		default:
			return Worktree{}, fmt.Errorf("git worktree list printed %q, which this reading does not know", attr)
		}
	}
	if w.Path == "" || (w.Branch != "" && w.Detached) {
		return Worktree{}, fmt.Errorf("git worktree list printed a record it cannot read: %q", record)
	}
	return w, nil
}

// BranchesMergedInto is the local branches, short names, whose tips ref already holds: those at
// ref's own tip or behind it (so ref's own branch, if it is one, is among them). ref is a name that
// resolves to a commit; one that does not, or that git would read as an option, is an error, so a
// typo never reads as "nothing is merged".
func (g *Git) BranchesMergedInto(ctx context.Context, dir, ref string) ([]string, error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return nil, fmt.Errorf("ref %q is not a name git would read as a commit", ref)
	}
	if _, err := g.run(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return nil, fmt.Errorf("ref %q does not resolve to a commit: %w", ref, err)
	}
	res, err := g.run(ctx, dir, "for-each-ref", "--merged="+ref, "--format=%(refname)", branchPrefix)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, full := range lines(res.Stdout) {
		name, ok := strings.CutPrefix(full, branchPrefix)
		if !ok {
			return nil, fmt.Errorf("git for-each-ref printed %q, not a local branch", full)
		}
		out = append(out, name)
	}
	return out, nil
}

// RemoveWorktree takes the linked worktree at path (absolute, as Worktrees prints it, or a link to
// it) away from the repository holding dir. It never forces: the main worktree, a locked one and
// one with any change, untracked files included, are refused with ErrWorktreeMain,
// ErrWorktreeLocked and ErrWorktreeDirty, and git's own refusal (a submodule, say) is returned with
// its words. Ignored files do not count as changes, as in git's own check, so they are deleted with
// the directory (build output, a local env file). A worktree whose directory is already gone
// cannot be looked at: git's error comes back, and git worktree prune is the verb for it. The
// branch the worktree had checked out is left to the caller.
func (g *Git) RemoveWorktree(ctx context.Context, dir, path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%w: %q is not an absolute path", ErrWorktreeUnknown, path)
	}
	named, err := resolved(path)
	if err != nil {
		return err
	}
	all, err := g.Worktrees(ctx, dir)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(all, func(w Worktree) bool { return w.Path == named })
	switch {
	case at < 0:
		return fmt.Errorf("%w: git lists no worktree at %s", ErrWorktreeUnknown, named)
	case at == 0:
		return fmt.Errorf("%w: %s", ErrWorktreeMain, named)
	case all[at].Locked:
		return fmt.Errorf("%w: %s (%s)", ErrWorktreeLocked, named, all[at].LockReason)
	}
	dirty, err := g.Dirty(ctx, named)
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("%w: %s", ErrWorktreeDirty, named)
	}
	_, err = g.checkedRun(ctx, dir, "worktree", "remove", named)
	return err
}
