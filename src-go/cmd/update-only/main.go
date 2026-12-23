// Command update-only runs the desktop's update steps and reports whether a reboot is needed,
// without ever shutting down or rebooting (issue #600).
package main

import (
	"context"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sysupdate"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	return sysupdate.App{Env: sysupdate.OSEnv(), IsRoot: os.Geteuid() == 0}.Run(context.Background(), args)
}
