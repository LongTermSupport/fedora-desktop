// Command _wsi-claude-token prints the Claude token file speech-to-text post-processing runs
// as: the token Settings name, or the one with the most allowance left.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/wsitoken"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	env, err := wsitoken.NewEnv()
	if err != nil {
		if _, werr := fmt.Fprintf(os.Stderr, "_wsi-claude-token: %v\n", err); werr != nil {
			return term.ExitFailure
		}
		return term.ExitFailure
	}
	return wsitoken.App{Env: env}.Run(context.Background(), args)
}
