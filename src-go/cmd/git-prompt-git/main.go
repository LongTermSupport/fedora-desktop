// Command git-prompt-git is the shell prompt's git: installed as git in a directory of its own,
// which the prompt hook puts first on PATH for bash-git-prompt's calls only, it runs those calls
// under gitx's hardening and refuses a checkout whose .git points elsewhere (internal/promptgit).
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/promptgit"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// walkedVar is the git directory the prompt hook's first call of this draw walked (P7).
const walkedVar = "GIT_PROMPT_WALKED"

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

func run(args []string, stdout, stderr io.Writer) term.ExitCode {
	dir, err := os.Getwd()
	if err != nil {
		return fail(stderr, err)
	}
	self, err := os.Executable()
	if err != nil {
		return fail(stderr, err)
	}
	path, err := promptgit.PathWithout(os.Getenv("PATH"), self)
	if err != nil {
		return fail(stderr, err)
	}
	if err := os.Setenv("PATH", path); err != nil {
		return fail(stderr, err)
	}
	app := promptgit.App{Dir: dir, Walked: os.Getenv(walkedVar), Runner: execx.OS{}, Stdout: stdout, Stderr: stderr}
	return app.Run(context.Background(), args)
}

func fail(stderr io.Writer, err error) term.ExitCode {
	if _, werr := fmt.Fprintf(stderr, "git-prompt-git: %v\n", err); werr != nil {
		return term.ExitFailure
	}
	return term.ExitFailure
}
