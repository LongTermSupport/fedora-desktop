// Command fd-disk-alert, installed as _fd-disk-alert, is the always-on disk alert (issue #654):
// the user unit fd-disk-alert.service runs it hourly.
package main

import (
	"context"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/diskalert"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	return diskalert.App{Env: diskalert.OSEnv()}.Run(context.Background(), args)
}
