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

// promptStatusFlags are the flags the prompt's status passes.
var promptStatusFlags = []string{
	"--porcelain", "--branch", "--ignore-submodules",
	"--untracked-files=no", "--untracked-files=normal", "--untracked-files=all",
}

// promptRevParseFlags are the rev-parse words the prompt passes (--git-path is promptGitPath).
var promptRevParseFlags = []string{"--show-toplevel", "--git-dir", "--git-common-dir", "--is-inside-work-tree", "--short", "HEAD"}

// PromptRefused is whether err is a checkout the prompt's git will not run in (its .git points
// elsewhere, or its own config names a program), as opposed to git's own refusal.
func PromptRefused(err error) bool {
	return errors.Is(err, ErrRepositoryRedirect) || errors.Is(err, ErrRepositoryProgram)
}

// PromptGit runs one git the shell prompt asks for in dir, hardened, and returns its output.
func (g *Git) PromptGit(ctx context.Context, dir string, args []string) (execx.Result, error) {
	verb, err := promptVerb(args)
	if err != nil {
		return execx.Result{}, err
	}
	r, err := within(dir)
	if err != nil {
		return execx.Result{}, err
	}
	if verb == "status" {
		return g.checkedRunIn(ctx, r, args...)
	}
	return g.runCmd(ctx, command(r, untrusted, args...))
}

// promptVerb is the verb of args, once it and each of its words is one the prompt uses.
func promptVerb(args []string) (string, error) {
	words := args
	if len(words) > 0 && words[0] == noOptionalLocks {
		words = words[1:]
	}
	refuse := func() (string, error) {
		return "", fmt.Errorf("%w: git %s", ErrPromptVerb, strings.Join(args, " "))
	}
	if len(words) == 0 {
		return refuse()
	}
	verb, rest := words[0], words[1:]
	ok := false
	switch verb {
	case "status":
		ok = allIn(rest, promptStatusFlags)
	case "rev-parse":
		ok = promptRevParse(rest)
	case "remote":
		ok = len(rest) == 0
	case "config":
		ok = slices.Equal(rest, []string{"--get", "remote.origin.url"})
	case "describe":
		ok = slices.Equal(rest, []string{"--tags", "--exact-match"})
	}
	if !ok {
		return refuse()
	}
	return verb, nil
}

// promptRevParse is whether rest is rev-parse words the prompt uses: the flags, and --git-path
// with a relative path that stays inside the git directory.
func promptRevParse(rest []string) bool {
	for i := 0; i < len(rest); i++ {
		if rest[i] == "--git-path" && i+1 < len(rest) && promptGitPath(rest[i+1]) {
			i++
			continue
		}
		if !slices.Contains(promptRevParseFlags, rest[i]) {
			return false
		}
	}
	return len(rest) > 0
}

// promptGitPath is a path relative to the git directory that does not climb out of it.
func promptGitPath(p string) bool {
	return p != "" && !filepath.IsAbs(p) && filepath.IsLocal(p) && !strings.HasPrefix(p, "-")
}

// allIn is whether every word is one of allowed.
func allIn(words, allowed []string) bool {
	for _, w := range words {
		if !slices.Contains(allowed, w) {
			return false
		}
	}
	return true
}
