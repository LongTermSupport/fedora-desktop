package gitx

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// Confined is a Git for one folder whose .git something untrusted could have written (ccc's
// folder, which its container mounts): every call names the folder's .git and work tree itself,
// so a gitfile or core.worktree there cannot point git elsewhere, and overrides the config keys
// that run a program, so a planted hook, fsmonitor, ssh command or pager never runs.
func Confined(r execx.Runner, folder string) *Git {
	return &Git{runner: r, global: ConfinedArgs(folder)}
}

// ConfinedArgs is the global options a Confined Git puts before every git command.
func ConfinedArgs(folder string) []string {
	return []string{
		"--git-dir=" + filepath.Join(folder, ".git"), "--work-tree=" + folder,
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.worktree=",
		"-c", "core.sshCommand=", "-c", "core.pager=cat",
	}
}

// InitRepo makes dir a new repository whose first branch is branch.
func (g *Git) InitRepo(ctx context.Context, dir, branch string) error {
	_, err := g.run(ctx, dir, "init", "--quiet", "--initial-branch", branch)
	return err
}

// SetLocalConfig sets key in dir's own repository config, so nothing global is needed or changed.
func (g *Git) SetLocalConfig(ctx context.Context, dir, key, value string) error {
	_, err := g.run(ctx, dir, "config", "--local", key, value)
	return err
}

// Dirty reports whether dir's work tree has any change, untracked files included.
func (g *Git) Dirty(ctx context.Context, dir string) (bool, error) {
	res, err := g.run(ctx, dir, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(res.Stdout)) != "", nil
}

// CommitAll stages every change in dir and commits it with message. The commit is never signed:
// a folder with no forge has no use for a signature, and a signing key that asks for a
// passphrase would stop the commit. No commit hook runs (--no-verify).
func (g *Git) CommitAll(ctx context.Context, dir, message string) error {
	if _, err := g.run(ctx, dir, "add", "--all"); err != nil {
		return err
	}
	_, err := g.run(ctx, dir, "-c", "commit.gpgsign=false", "commit", "--no-verify", "--quiet", "--message", message)
	return err
}
