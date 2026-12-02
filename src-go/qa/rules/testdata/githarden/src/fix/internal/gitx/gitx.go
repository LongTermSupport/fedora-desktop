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
	return command(dir, ssh, "status", "--ignore-submodules=dirty")
}

// Dirty goes through the checked runner.
func (g *Git) Dirty(dir string) execx.Cmd {
	return g.checkedRun(nil, dir, "status", "--porcelain", "--ignore-submodules")
}

// Log reaches no program a checkout names: no check is owed.
func (g *Git) Log(dir string) execx.Cmd {
	return g.run(nil, dir, "log", "--format=%H")
}

// Add is the review-2 defect: add can run a clean filter, and runs past the check.
func (g *Git) Add(dir string) execx.Cmd {
	return g.run(nil, dir, "add", "--all") // want `git add run past the config check` `git add recurses into submodules`
}

// Commit hides its verb behind -c pairs.
func (g *Git) Commit(dir string) execx.Cmd {
	return g.run(nil, dir, "-c", "commit.gpgsign=false", "commit") // want `git commit run past the config check`
}

// FetchBare builds a fetch with no check first.
func (g *Git) FetchBare(dir string) execx.Cmd {
	return command(dir, "ssh", "--quiet", "fetch") // want `git fetch run past the config check` `git fetch reaches a remote with no transport check`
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

// checkedRemote is the transport check, which reads the config first.
func (g *Git) checkedRemote(ctx any, dir string) string {
	return g.checked(ctx, dir)
}

// SubmoduleStatus is review 5's B1: a status that starts a child git in each submodule.
func (g *Git) SubmoduleStatus(dir string) execx.Cmd {
	return g.checkedRun(nil, dir, "--no-optional-locks", "status", "--porcelain") // want `git status recurses into submodules`
}

// UntrackedOnly ignores only the untracked files of a submodule, which still runs its filter.
func (g *Git) UntrackedOnly(dir string) execx.Cmd {
	return g.checkedRun(nil, dir, "status", "--ignore-submodules=untracked") // want `git status recurses into submodules`
}

// DiffBuilt builds a diff with no ignore flag.
func (g *Git) DiffBuilt(dir string) execx.Cmd {
	return command(dir, g.checked(nil, dir), "diff", "--stat") // want `git diff recurses into submodules`
}

// PromptAny hands the checked runner a slice, which could hide a status without the flag.
func (g *Git) PromptAny(dir string, args []string) execx.Cmd {
	return g.checkedRun(nil, dir, args...) // want `git arguments this rule cannot read`
}

// FetchChecked is review 5's B2: the config check, but no transport check.
func (g *Git) FetchChecked(dir string) execx.Cmd {
	return command(dir, g.checked(nil, dir), "fetch", "--quiet") // want `git fetch reaches a remote with no transport check`
}

// FetchThroughRunner reaches a remote through the checked runner.
func (g *Git) FetchThroughRunner(dir string) execx.Cmd {
	return g.checkedRun(nil, dir, "fetch", "origin") // want `git fetch reaches a remote with no transport check`
}

// FetchRemote checks the transport, then builds through the seam: clean.
func (g *Git) FetchRemote(dir string) execx.Cmd {
	return command(dir, g.checkedRemote(nil, dir), "fetch", "--quiet")
}

// LsRemoteRun runs a remote verb through run, even after the transport check.
func (g *Git) LsRemoteRun(dir string) execx.Cmd {
	t := g.checkedRemote(nil, dir)
	return g.run(nil, dir, "ls-remote", t) // want `git ls-remote run past the config check` `git ls-remote reaches a remote with no transport check`
}

// noGitlinks refuses an index that holds a gitlink.
func (g *Git) noGitlinks(dir string) error { return nil }

// AddChecked refuses gitlinks first, then adds behind the config check: clean.
func (g *Git) AddChecked(dir string) (execx.Cmd, error) {
	if err := g.noGitlinks(dir); err != nil {
		return execx.Cmd{}, err
	}
	return g.checkedRun(nil, dir, "add", "--all"), nil
}

// AddUnlinked adds behind the config check but never refuses a gitlink.
func (g *Git) AddUnlinked(dir string) execx.Cmd {
	return g.checkedRun(nil, dir, "add", "--all") // want `git add recurses into submodules`
}

// revParseOperand is a word asked of rev-parse, never an option of git's own (owner, issue #471
// 1a): rev-parse's --git-dir is a query.
type revParseOperand string

// revParseQueries are the rev-parse queries a caller may ask: clean.
var revParseQueries = []revParseOperand{"--show-toplevel", "--git-dir", "--git-common-dir"}

// looseQueries hold the option in a plain string, which can reach git anywhere.
var looseQueries = []string{"--show-toplevel", "--git-dir"} // want `git repository named outside gitx.command`

// GitDirQuery asks rev-parse where the git directory is: clean.
func (g *Git) GitDirQuery(dir string) execx.Cmd {
	return g.run(nil, dir, "rev-parse", "--git-dir")
}

// GitDirBeforeVerb gives the option to git itself, before the verb.
func (g *Git) GitDirBeforeVerb(dir string) execx.Cmd {
	return g.run(nil, dir, "--git-dir", "/other/.git", "rev-parse") // want `git repository named outside gitx.command`
}

// GitDirAfterLog gives the option after another verb, which is no query.
func (g *Git) GitDirAfterLog(dir string) execx.Cmd {
	return g.run(nil, dir, "log", "--git-dir") // want `git repository named outside gitx.command`
}

// AskedQuery passes a query of the list on after rev-parse: clean.
func (g *Git) AskedQuery(dir string) execx.Cmd {
	return g.run(nil, dir, "rev-parse", string(revParseQueries[1]))
}

// QueryAsOption gives a query of the list to git as its own option.
func (g *Git) QueryAsOption(dir string) execx.Cmd {
	return g.run(nil, dir, string(revParseQueries[1]), "/other/.git", "log") // want `git arguments this rule cannot read` `rev-parse operand given to git outside rev-parse`
}

// QueryLeaked turns a query into a plain string, which can reach git anywhere.
func QueryLeaked() string {
	return string(revParseQueries[1]) // want `rev-parse operand given to git outside rev-parse`
}

// QueryWithValue is an assignment form, never a query.
var QueryWithValue = revParseOperand("--git-dir=/other/.git") // want `git repository named outside gitx.command`

// LoginByEnv is the owner's question 3 class (issue #471): a login chosen past the seam's
// trusted-remote gate, as the prompt fetch's GIT_SSH_COMMAND once outranked it.
func (g *Git) LoginByEnv(dir string) execx.Cmd {
	c := g.run(nil, dir, "log")
	c.Env = append(c.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes") // want `git login chosen outside gitx.command`
	return c
}

// LoginByConfig names a credential helper on git's own command line, past the gate.
func (g *Git) LoginByConfig(dir string) execx.Cmd {
	return g.run(nil, dir, "-c", "credential.helper=store", "log") // want `git login chosen outside gitx.command`
}

// LoginSSHByConfig names an ssh command on git's own command line, past the gate.
func (g *Git) LoginSSHByConfig(dir string) execx.Cmd {
	return g.run(nil, dir, "-c", "core.sshCommand=ssh", "log") // want `git login chosen outside gitx.command`
}

// NoAskPass empties a prompt program: it chooses no login, so it is clean.
func (g *Git) NoAskPass(dir string) execx.Cmd {
	return g.run(nil, dir, "-c", "core.askPass=", "log")
}
