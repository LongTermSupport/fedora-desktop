// Package promptgit is the git-prompt-git command (Plan 00266 review 4, issue #445): the git
// the shell prompt runs. bash-git-prompt runs git in whatever directory the person is in each
// time it draws, a checkout a container mounts and writes included, so a plain git there would
// start the core.fsmonitor, hooks, pager or filter that checkout's own .git/config names, on the
// host. The prompt hook in ~/.bashrc puts this command first on PATH, named git, for the prompt's
// own calls only (/var/local/git-prompt-hardened.bash).
//
// Expectations, each pinned by a test:
//
//   - P1 git runs in the directory under gitx's hardening (gitx.PromptGit), its output is this
//     command's output and its exit status this command's.
//   - P2 git's own refusal keeps git's exit status and words on stderr.
//   - P3 a checkout whose .git points elsewhere (a link, a gitfile that is no linked worktree
//     git made) or whose own config names a program a status could start is exit 78
//     (ExitConfig) and git never starts: the prompt shows a mark and no git status there.
//   - P4 a git the prompt never runs (any verb or flag gitx.PromptGit does not list) is exit 64.
//   - P5 a git that cannot start is exit 1.
//   - P6 the directory this command is installed in is dropped from PATH (PathWithout) before
//     git is looked up, so the git started is the real one.
//   - P7 --prompt-walk (the hook's first call of each draw, Plan 00266 review 5, S1) walks the
//     checkout's git directory and prints its identity (gitx.PromptWalked), or nothing outside a
//     repository; a refusal is P3's. The hook passes it to the draw's other calls as
//     GIT_PROMPT_WALKED (App.Walked), and those skip the walk while it names the same directory.
//   - P8 every status runs with --ignore-submodules=dirty whatever the prompt asked, and the
//     prompt's config --get remote.origin.url is refused (P4): its only use is the URL in PS1
//     (Plan 00266 review 5, B1 and N2).
package promptgit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// App is the command: the directory git runs in, the git directory this prompt draw already
// walked (GIT_PROMPT_WALKED, or ""), the runner it starts git through (by gitx), and where git's
// output and the diagnostics go.
type App struct {
	Dir    string
	Walked string
	Runner execx.Runner
	Stdout io.Writer
	Stderr io.Writer
}

// WalkFlag is the hook's first call of a draw (P7).
const WalkFlag = "--prompt-walk"

// Run runs the prompt's git with args.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	if len(args) == 1 && args[0] == WalkFlag {
		return a.walk()
	}
	res, err := hostgit.New(a.Runner).PromptGit(ctx, a.Dir, a.Walked, args)
	if err == nil {
		if _, werr := a.Stdout.Write(res.Stdout); werr != nil {
			return term.ExitFailure
		}
		return term.ExitOK
	}
	if exitErr, ok := errors.AsType[*execx.ExitError](err); ok && exitErr.Signal == 0 && exitErr.Code > 0 {
		if _, werr := io.WriteString(a.Stderr, exitErr.Stderr); werr != nil {
			return term.ExitFailure
		}
		return term.PassThrough(exitErr.Code)
	}
	switch {
	case gitx.PromptRefused(err):
		return a.fail(term.ExitConfig, err)
	case errors.Is(err, gitx.ErrPromptVerb):
		return a.fail(term.ExitUsage, err)
	}
	return a.fail(term.ExitFailure, err)
}

// walk prints the identity of the git directory a.Dir is in, once walked (P7).
func (a App) walk() term.ExitCode {
	id, err := gitx.PromptWalked(a.Dir)
	if err != nil {
		if gitx.PromptRefused(err) {
			return a.fail(term.ExitConfig, err)
		}
		return a.fail(term.ExitFailure, err)
	}
	if _, err := fmt.Fprintln(a.Stdout, id); err != nil {
		return term.ExitFailure
	}
	return term.ExitOK
}

func (a App) fail(code term.ExitCode, err error) term.ExitCode {
	if _, werr := fmt.Fprintf(a.Stderr, "git-prompt-git: %v\n", err); werr != nil {
		return term.ExitFailure
	}
	return code
}

// PathWithout is path (a PATH value) without every directory whose git is the file self.
func PathWithout(path, self string) (string, error) {
	selfInfo, err := os.Stat(self)
	if err != nil {
		return "", fmt.Errorf("git-prompt-git cannot find itself, so it cannot keep itself off PATH: %w", err)
	}
	var kept []string
	for _, dir := range filepath.SplitList(path) {
		if dir != "" {
			isSelf, err := holdsSelf(dir, selfInfo)
			if err != nil {
				return "", err
			}
			if isSelf {
				continue
			}
		}
		kept = append(kept, dir)
	}
	return strings.Join(kept, string(os.PathListSeparator)), nil
}

// cannotHoldAGit is whether err, from looking at a PATH entry's git, says the entry cannot be
// reached: no permission, a link loop, a name too long, a dead or stale mount (ENOTCONN, EIO,
// ESTALE). The shell's own exec of that entry's git would fail with the same error, so no git can
// run from there and the entry is not this command; skipping it is right, and failing every prompt
// git call for one bad entry is worse than needed. The errno is read, not discarded: any other
// error is not in this list, and still stops the run.
func cannotHoldAGit(err error) bool {
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	for _, errno := range []syscall.Errno{syscall.ELOOP, syscall.ENAMETOOLONG, syscall.ENOTCONN, syscall.EIO, syscall.ESTALE} {
		if errors.Is(err, errno) {
			return true
		}
	}
	return false
}

// holdsSelf is whether dir's git is the file self. No git there, or an entry that cannot be
// reached (cannotHoldAGit), is no; any other failure to look is an error, since this command might
// be what is there.
func holdsSelf(dir string, self os.FileInfo) (bool, error) {
	path := filepath.Join(dir, "git")
	info, err := os.Stat(path)
	if fsx.Absent(err) || cannotHoldAGit(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("git-prompt-git cannot keep itself off PATH: %s cannot be looked at: %w", path, err)
	}
	return os.SameFile(info, self), nil
}
