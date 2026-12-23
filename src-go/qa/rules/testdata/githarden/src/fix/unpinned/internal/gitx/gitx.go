// Package gitx is the review 3 B1 defect: a seam that hardens git but never pins its repository,
// so the checkout's core.worktree or .git file chooses where status, add and commit work.
package gitx

import "fix/internal/execx"

// command hardens but does not pin.
func command(dir string, args ...string) execx.Cmd { // want `git command built without the GIT_DIR pin` `git command built without the GIT_COMMON_DIR pin` `git command built without the GIT_WORK_TREE pin`
	return execx.Cmd{Name: "git", Args: args, Dir: dir, Env: []string{"GIT_CONFIG_COUNT=1"}}
}

// Status runs through the seam.
func Status(dir string) execx.Cmd {
	return command(dir, "log")
}

// repo is where a git runs.
type repo struct{ gitDir string }

// pinned makes a repo without walking its git directory.
func pinned(dir string) repo { // want `gitx.pinned never walks the git directory`
	return repo{gitDir: dir}
}
