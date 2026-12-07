// Command watermark puts a visible watermark and commercial-licence metadata on one image.
package main

import (
	"context"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/watermark"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	return watermark.App{Env: watermark.NewEnv()}.Run(context.Background(), args)
}
