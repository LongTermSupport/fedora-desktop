// Package promptfetch is the _git-prompt-fetch command (Plan 00183, #52): the background fetch
// bash-git-prompt starts from the shell prompt, made unable to ask for anything. Upstream runs
// `GIT_TERMINAL_PROMPT=0 git fetch`, which still lets ssh ask for a key's passphrase on the
// terminal when the key is not in the agent; the prompt hook in ~/.bashrc runs this instead.
//
// Expectations, each pinned by a test:
//
//   - F1 it runs `git -c core.askPass= fetch --quiet` in the checkout with stdin from /dev/null.
//   - F2 the fetch has GIT_TERMINAL_PROMPT=0 and SSH_ASKPASS_REQUIRE=never, GIT_ASKPASS and
//     SSH_ASKPASS removed, and ssh in BatchMode: no passphrase, password, host-key question or
//     askpass window.
//   - F3 BatchMode is added to the ssh command git would have used, never in its place:
//     GIT_SSH_COMMAND from the environment, else core.sshCommand (a per-account key), else
//     GIT_SSH as one quoted word, else ssh.
//   - F4 a config git cannot read is exit 1 and fetches nothing.
//   - F5 a failed fetch is exit 1 with git's words on stderr.
//   - F6 --help or -h prints the usage on stdout (exit 0); any other argument is a usage error
//     (exit 64). Either way nothing runs.
//   - F7 the checkout may be one a container mounts, whose .git/config the container can write
//     (Plan 00266 Phase A): a core.sshCommand of the repository's own scope is used only in
//     play-github-cli-multi.yml's per-account shape, and a repository whose own config sets
//     another, or names any program git would start (gitx's checked), is exit 1 and fetches
//     nothing.
//   - F8 the run is bounded by FetchBound, so a remote that never answers cannot keep a fetch
//     running into the next one bash-git-prompt starts.
//   - F9 the host's logins reach only the host's trusted remotes (Plan 00266 review 5, owner
//     question 3; gitx's trusted.go): ssh runs behind gitx's gate, which refuses any other
//     remote before ssh starts. The checkout's own config, which a container can write, cannot
//     add to the list (/etc/git-trusted-remotes).
//   - F10 no https remote gets the host's logins (the owner's answer to Q14, #471): every checkout
//     may be one a container mounts, and the container could rewrite its https settings between
//     the check and git reading them. An https remote is fetched with no login; a failed fetch
//     says the login was skipped, why, and that an ssh remote works (gitx's FetchUnattended, T6).
package promptfetch

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
	"github.com/LongTermSupport/lts-agentic-go-kit/shellword"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// batchMode makes ssh fail rather than ask for a passphrase, a password or a host key.
const batchMode = " -o BatchMode=yes"

// FetchBound is the most one run may take. bash-git-prompt starts a fetch when the last is five
// minutes old; a no-op fetch takes under a second (Plan 00266, the measurement), so this only
// ends a fetch that is stuck.
const FetchBound = 4 * time.Minute

// App is the command: the checkout it fetches, the environment it reads, the runner it starts
// git through (by gitx), and where its diagnostics go.
type App struct {
	Dir    string
	Getenv func(string) string
	Runner execx.Runner
	Stdout io.Writer // the usage, when asked for; a fetch prints nothing there
	Stderr io.Writer
}

// usage is the answer to --help, the one argument the command takes.
const usage = "usage: _git-prompt-fetch\n\n" +
	"Fetches the remotes of the checkout in the working directory for the shell prompt, with no\n" +
	"way to ask for a passphrase, a password or a host key: what would ask fails instead.\n"

// Run fetches a.Dir's remotes without a way to prompt.
func (a App) Run(ctx context.Context, args []string) term.ExitCode {
	if term.AsksHelp(args) {
		if _, err := io.WriteString(a.Stdout, usage); err != nil {
			return a.fail(term.ExitFailure, "write the usage: "+err.Error())
		}
		return term.ExitOK
	}
	if len(args) > 0 {
		return a.fail(term.ExitUsage, "takes no arguments; usage: _git-prompt-fetch")
	}
	ctx, cancel := context.WithTimeout(ctx, FetchBound)
	defer cancel()
	git := hostgit.New(a.Runner)
	ssh, err := a.sshCommand(ctx, git)
	if err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	if err := git.FetchUnattended(ctx, a.Dir, ssh+batchMode); err != nil {
		return a.fail(term.ExitFailure, err.Error())
	}
	return term.ExitOK
}

// sshCommand is the ssh command git would use for a.Dir, as a shell command line.
func (a App) sshCommand(ctx context.Context, git *gitx.Git) (string, error) {
	if c := a.Getenv("GIT_SSH_COMMAND"); c != "" {
		return c, nil
	}
	configured, set, err := git.SSHCommand(ctx, a.Dir)
	if err != nil {
		return "", fmt.Errorf("read core.sshCommand: %w", err)
	}
	if set {
		return configured, nil
	}
	if program := a.Getenv("GIT_SSH"); program != "" {
		return shellword.Quote(program), nil
	}
	return "ssh", nil
}

func (a App) fail(code term.ExitCode, msg string) term.ExitCode {
	if _, err := fmt.Fprintf(a.Stderr, "_git-prompt-fetch: %s\n", msg); err != nil {
		return term.ExitFailure
	}
	return code
}
