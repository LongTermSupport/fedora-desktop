package gitx

import (
	"context"
	"fmt"
	"strings"
)

// InitRepo makes dir a new repository whose first branch is branch.
func (g *Git) InitRepo(ctx context.Context, dir, branch string) error {
	r, err := exactly(dir)
	if err != nil {
		return err
	}
	_, err = g.runIn(ctx, r, "init", "--quiet", "--initial-branch", branch)
	return err
}

// SetLocalConfig sets key in dir's own repository config, so nothing global is needed or changed.
func (g *Git) SetLocalConfig(ctx context.Context, dir, key, value string) error {
	r, err := exactly(dir)
	if err != nil {
		return err
	}
	_, err = g.runIn(ctx, r, "config", "--local", key, value)
	return err
}

// Dirty reports whether dir's work tree has any change, untracked files included.
func (g *Git) Dirty(ctx context.Context, dir string) (bool, error) {
	r, err := exactly(dir)
	if err != nil {
		return false, err
	}
	res, err := g.checkedRunIn(ctx, r, "status", "--porcelain", "--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(res.Stdout)) != "", nil
}

// CommitAll stages every change in dir and commits it with message. The commit is never signed:
// a folder with no forge has no use for a signature, and a signing key that asks for a
// passphrase would stop the commit.
func (g *Git) CommitAll(ctx context.Context, dir, message string) error {
	r, err := exactly(dir)
	if err != nil {
		return err
	}
	t, err := g.checked(ctx, r)
	if err != nil {
		return err
	}
	if err := g.noGitlinks(ctx, r); err != nil {
		return err
	}
	if _, err := g.runCmd(ctx, command(r, t, "add", "--all")); err != nil {
		return err
	}
	_, err = g.checkedRunIn(ctx, r, "commit", "--quiet", "--message", message)
	return err
}

// gitlinkMode is a submodule's mode in the index.
const gitlinkMode = "160000 "

// noGitlinks refuses a repository whose index holds a gitlink (a submodule). add refreshes each
// gitlink by starting a child git in that submodule, which reads the submodule's own config (no
// check saw it, no pin reaches it), and add takes no --ignore-submodules (Plan 00266 review 5, B1,
// its sweep). Like checked, this is a read made before git's own: an index a container rewrites
// between the two is the same residual.
func (g *Git) noGitlinks(ctx context.Context, r repo) error {
	res, err := g.runIn(ctx, r, "ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	for entry := range strings.SplitSeq(string(res.Stdout), "\x00") {
		if strings.HasPrefix(entry, gitlinkMode) {
			path := entry[strings.IndexByte(entry, '\t')+1:]
			return fmt.Errorf("%w: %s holds the submodule %s, and staging there would start git in it under that submodule's own config, which the host has not checked; commit there yourself",
				ErrRepositoryProgram, r.dir, path)
		}
	}
	return nil
}
