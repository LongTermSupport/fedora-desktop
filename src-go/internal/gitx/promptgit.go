package gitx

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

// The shell prompt (bash-git-prompt, ~/.bashrc) runs git in whatever directory the person is in,
// a checkout a container mounts included, every time it draws. Its git is this package's
// command, through git-prompt-git (Plan 00266 review 4): the hardening, the repository found by
// within and pinned, and a status (the one prompt verb that can reach a filter) refused first
// when the checkout's own config names a program. Only the verbs and flags the prompt uses run.

// ErrPromptVerb is a git the prompt never runs; errors.Is matches every such refusal.
var ErrPromptVerb = errors.New("not a git the shell prompt runs")

// noOptionalLocks is the global option the prompt's status passes, which takes no lock.
const noOptionalLocks = "--no-optional-locks"

// ignoreSubmodulesDirty is passed to every status the prompt runs, whatever it asked for: without
// it status starts a child git in each populated submodule, which reads the submodule's own
// config (no check saw it, no pin reaches it), so a filter that config names ran on the host
// (Plan 00266 review 5, B1). bash-git-prompt passes --ignore-submodules only when
// GIT_PROMPT_IGNORE_SUBMODULES=1, which the checkout's own .bash-git-rc can set back to 0.
const ignoreSubmodulesDirty = "--ignore-submodules=dirty"

// promptStatusFlags are the flags the prompt's status passes: --porcelain and --branch always,
// --ignore-submodules when asked, and one --untracked-files (promptUntracked).
var promptStatusFlags = []string{"--porcelain", "--branch", "--ignore-submodules"}

// promptUntracked are the --untracked-files modes the prompt passes; normal is git's own default.
var promptUntracked = []string{"no", "normal", "all"}

// untrackedFlag is the prefix of a status's untracked-files mode.
const untrackedFlag = "--untracked-files="

// revParseOperand is a word asked of rev-parse. In rev-parse --git-dir the word is a query, where
// before the verb it would choose another repository; project_git_unhardened lets an option word
// of this type stand, and lets its value reach git only after a constant rev-parse (issue #471).
type revParseOperand string

// promptRevParse are the rev-parse queries the prompt makes, each one word; --short HEAD and
// --git-path <path> are read on their own (promptCall).
var promptRevParse = []revParseOperand{"--show-toplevel", "--git-dir", "--git-common-dir", "--is-inside-work-tree"}

// PromptRefused is whether err is a checkout the prompt's git will not run in (its .git points
// elsewhere, or its own config names a program), as opposed to git's own refusal.
func PromptRefused(err error) bool {
	return errors.Is(err, ErrRepositoryRedirect) || errors.Is(err, ErrRepositoryProgram)
}

// PromptGit runs one git the shell prompt asks for in dir, hardened, and returns its output.
// walked is what PromptWalked printed earlier in the same prompt draw (or ""): a git directory it
// names, still the same directory, is not walked again (repo.go, walkedAlready).
func (g *Git) PromptGit(ctx context.Context, dir, walked string, args []string) (execx.Result, error) {
	call, err := promptCall(args)
	if err != nil {
		return execx.Result{}, err
	}
	r, err := withinWalked(dir, walked)
	if err != nil {
		return execx.Result{}, err
	}
	switch call.verb {
	case "status":
		return g.checkedRunIn(ctx, r, noOptionalLocks, "status", ignoreSubmodulesDirty, "--porcelain", "--branch", untrackedFlag+call.operand)
	case "rev-parse":
		switch {
		case call.gitPath:
			return g.runIn(ctx, r, "rev-parse", "--git-path", call.operand)
		case call.operand == "--short":
			return g.runIn(ctx, r, "rev-parse", "--short", "HEAD")
		case slices.Contains(promptRepositoryPaths, revParseOperand(call.operand)):
			return g.promptRepositoryPath(ctx, r, revParseOperand(call.operand))
		}
		return g.runIn(ctx, r, "rev-parse", call.operand)
	case "describe":
		return g.runIn(ctx, r, "describe", "--tags", "--exact-match")
	}
	return g.runIn(ctx, r, "remote")
}

// promptRepositoryPaths are the rev-parse queries for the repository's own directories, which
// PromptGit answers from the repository it found and pinned instead of passing them to git (Plan
// 00266 review 5): git, given the pins, would echo them back with the pin's trailing "/.".
var promptRepositoryPaths = []revParseOperand{"--git-dir", "--git-common-dir"}

// promptRepositoryPath is the git directory (or common directory) of r, as git finding the
// repository itself names it absolutely, once git agrees r is a repository (its own refusal
// otherwise, exit 128 and its words).
func (g *Git) promptRepositoryPath(ctx context.Context, r repo, query revParseOperand) (execx.Result, error) {
	if _, err := g.runIn(ctx, r, "rev-parse", "--is-inside-work-tree"); err != nil {
		return execx.Result{}, err
	}
	dir := r.gitDir
	if query != promptRepositoryPaths[0] {
		dir = r.commonDir
	}
	return execx.Result{Stdout: []byte(strings.TrimSuffix(dir, pinnedDirSuffix) + "\n")}, nil
}

// promptCallShape is one git the prompt runs: the verb, and the one word that varies.
type promptCallShape struct {
	verb, operand string
	gitPath       bool
}

// promptCall is the git args ask for, once it is one the prompt runs (bash-git-prompt at the
// play's pin: gitprompt.sh and gitstatus.sh); any other is ErrPromptVerb. config --get
// remote.origin.url is not one: bash-git-prompt asks it only to put the URL in PS1, which the
// hook keeps off (review 5, N2).
func promptCall(args []string) (promptCallShape, error) {
	words := args
	if len(words) > 0 && words[0] == noOptionalLocks {
		words = words[1:]
	}
	refuse := func() (promptCallShape, error) {
		return promptCallShape{}, fmt.Errorf("%w: git %s", ErrPromptVerb, strings.Join(args, " "))
	}
	if len(words) == 0 {
		return refuse()
	}
	verb, rest := words[0], words[1:]
	switch {
	case verb == "status":
		if mode, ok := promptStatus(rest); ok {
			return promptCallShape{verb: verb, operand: mode}, nil
		}
	case verb == "rev-parse" && len(rest) == 1 && slices.Contains(promptRevParse, revParseOperand(rest[0])):
		return promptCallShape{verb: verb, operand: rest[0]}, nil
	case verb == "rev-parse" && slices.Equal(rest, []string{"--short", "HEAD"}):
		return promptCallShape{verb: verb, operand: rest[0]}, nil
	case verb == "rev-parse" && len(rest) == 2 && rest[0] == "--git-path" && promptGitPath(rest[1]):
		return promptCallShape{verb: verb, operand: rest[1], gitPath: true}, nil
	case verb == "remote" && len(rest) == 0,
		verb == "describe" && slices.Equal(rest, []string{"--tags", "--exact-match"}):
		return promptCallShape{verb: verb}, nil
	}
	return refuse()
}

// promptStatus is the untracked-files mode of a status the prompt asks for: --porcelain and
// --branch present, at most one mode (normal when none), and nothing else of its own.
func promptStatus(rest []string) (string, bool) {
	mode, modes := "normal", 0
	for _, w := range rest {
		if m, ok := strings.CutPrefix(w, untrackedFlag); ok && slices.Contains(promptUntracked, m) {
			mode, modes = m, modes+1
			continue
		}
		if !slices.Contains(promptStatusFlags, w) {
			return "", false
		}
	}
	return mode, modes <= 1 && slices.Contains(rest, "--porcelain") && slices.Contains(rest, "--branch")
}

// promptGitPath is a path relative to the git directory that does not climb out of it.
func promptGitPath(p string) bool {
	return p != "" && !filepath.IsAbs(p) && filepath.IsLocal(p) && !strings.HasPrefix(p, "-")
}

// PromptWalked walks the git directory of the repository holding dir, as every prompt git does,
// and names it as it is now (walkedAlready), for the rest of one prompt draw to pass to
// PromptGit; "" for a dir in no repository. A refusal is the walk's, as PromptGit's would be.
func PromptWalked(dir string) (string, error) {
	r, err := within(dir)
	if err != nil {
		return "", err
	}
	return dirIdentity(strings.TrimSuffix(r.commonDir, pinnedDirSuffix)), nil
}
