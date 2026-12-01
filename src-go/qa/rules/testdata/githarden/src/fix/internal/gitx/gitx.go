// Package gitx is the fixture's git seam: command is the one builder of a git command, and the
// defects are a verb that builds its own, and a verb that can start a program by a name of the
// checkout's choosing run past the config check.
package gitx

import "fix/internal/execx"

const gitProgram = "git"

// Git runs git.
type Git struct{}

// command is the seam: every git runs under the hardening, pinned to its repository.
func command(dir, ssh string, args ...string) execx.Cmd {
	return execx.Cmd{Name: gitProgram, Args: args, Dir: dir, Env: []string{"GIT_CONFIG_COUNT=1", ssh, "GIT_DIR=" + dir + "/.git/.", "GIT_COMMON_DIR=" + dir + "/.git/.", "GIT_WORK_TREE=" + dir}}
}

func (g *Git) run(ctx any, dir string, args ...string) execx.Cmd {
	return command(dir, "ssh", args...)
}

func (g *Git) checked(ctx any, dir string) string {
	return "ssh"
}

func (g *Git) checkedRun(ctx any, dir string, args ...string) execx.Cmd {
	return command(dir, g.checked(ctx, dir), args...)
}

// ProjectHere is the defect: its git reads the checkout's own config unhardened.
func ProjectHere(dir string) execx.Cmd {
	return execx.Cmd{Name: gitProgram, Args: []string{"rev-parse"}, Dir: dir} // want `git command built outside gitx.command`
}

// Fetch spells the program out.
func Fetch(dir string) *execx.Cmd {
	return &execx.Cmd{Dir: dir, Name: "git"} // want `git command built outside gitx.command`
}

// Status reads the config first, then builds through the seam.
func (g *Git) Status(dir string) execx.Cmd {
	ssh := g.checked(nil, dir)
	return command(dir, ssh, "status")
}

// Dirty goes through the checked runner.
func (g *Git) Dirty(dir string) execx.Cmd {
	return g.checkedRun(nil, dir, "status", "--porcelain")
}

// Log reaches no program a checkout names: no check is owed.
func (g *Git) Log(dir string) execx.Cmd {
	return g.run(nil, dir, "log", "--format=%H")
}

// Add is the review-2 defect: add can run a clean filter, and runs past the check.
func (g *Git) Add(dir string) execx.Cmd {
	return g.run(nil, dir, "add", "--all") // want `git add run past the config check`
}

// Commit hides its verb behind -c pairs.
func (g *Git) Commit(dir string) execx.Cmd {
	return g.run(nil, dir, "-c", "commit.gpgsign=false", "commit") // want `git commit run past the config check`
}

// FetchBare builds a fetch with no check first.
func (g *Git) FetchBare(dir string) execx.Cmd {
	return command(dir, "ssh", "--quiet", "fetch") // want `git fetch run past the config check`
}

// Any hides its verb in a slice.
func (g *Git) Any(dir string, args []string) execx.Cmd {
	return g.run(nil, dir, args...) // want `git arguments this rule cannot read`
}

// Named hides its verb in a variable.
func (g *Git) Named(dir, verb string) execx.Cmd {
	return g.run(nil, dir, verb) // want `git arguments this rule cannot read`
}

// List runs another program.
func List(dir string) execx.Cmd {
	return execx.Cmd{Name: "ls", Dir: dir}
}

// Elsewhere is review 3's B1 class: a repository named past the seam's pins.
func (g *Git) Elsewhere(dir string) execx.Cmd {
	c := g.run(nil, dir, "log")
	c.Env = append(c.Env, "GIT_DIR=/other/.git") // want `git repository named outside gitx.command`
	return c
}

// Moved runs the pinned command from another directory.
func (g *Git) Moved(dir string) execx.Cmd {
	c := g.run(nil, dir, "log")
	c.Dir = "/other" // want `git command's Dir replaced after gitx.command built it`
	return c
}

// Replaced drops the pins with the rest of the environment.
func (g *Git) Replaced(dir string) execx.Cmd {
	c := g.run(nil, dir, "log")
	c.Env = []string{"LC_ALL=C"} // want `git command's Env replaced after gitx.command built it`
	return c
}

// Appended keeps the pins: adding to the environment is the allowed form.
func (g *Git) Appended(dir string) execx.Cmd {
	c := g.run(nil, dir, "log")
	c.Env = append(c.Env, "LC_ALL=C")
	c.Unset = append(c.Unset, "GIT_ASKPASS")
	return c
}

// ChangeDir names another work tree on git's own command line.
func (g *Git) ChangeDir(dir string) execx.Cmd {
	return g.run(nil, dir, "-C", "/other", "log") // want `git repository named outside gitx.command`
}

// GitDirOption names another repository by option.
func (g *Git) GitDirOption(dir string) execx.Cmd {
	return g.run(nil, dir, "--git-dir=/other/.git", "log") // want `git repository named outside gitx.command`
}

// repo is where a git runs.
type repo struct{ dir, gitDir string }

// linkFreeGitDir is the walk of a git directory.
func linkFreeGitDir(string) error { return nil }

// pinned walks first: clean.
func pinned(dir string) (repo, error) {
	if err := linkFreeGitDir(dir); err != nil {
		return repo{}, err
	}
	return repo{dir: dir, gitDir: dir + "/.git"}, nil
}

// Unwalked is review 4's B1': a repo with a git directory nobody walked.
func Unwalked(dir string) repo {
	return repo{dir: dir, gitDir: dir + "/.git"} // want `repo with a git directory made outside gitx.pinned`
}

// Positional sets the git directory by position.
func Positional(dir string) repo {
	return repo{dir, dir} // want `repo with a git directory made outside gitx.pinned`
}

// Nowhere names no git directory: clean.
func Nowhere() repo { return repo{dir: "/"} }
