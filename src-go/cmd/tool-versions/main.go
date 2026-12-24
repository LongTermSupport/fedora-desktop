// Command tool-versions updates this host's copies of our own tools within their version ranges.
package main

import (
	"context"
	"os"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	ctx, stop := execx.SignalContext(context.Background())
	defer stop()
	return toolrange.NewEnv().Run(ctx, args)
}
