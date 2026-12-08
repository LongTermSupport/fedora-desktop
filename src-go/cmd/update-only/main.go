// Command update-only runs the desktop's update steps and reports whether a reboot is needed,
// without ever shutting down or rebooting (issue #600).
package main

import (
	"context"
	"os"
	"os/exec"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sysupdate"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	env := sysupdate.Env{
		Runner: execx.OS{}, Stdout: os.Stdout, Stderr: os.Stderr,
		LookPath: exec.LookPath, Sleep: time.Sleep, Getenv: os.Getenv,
	}
	return sysupdate.App{Env: env, IsRoot: os.Geteuid() == 0}.Run(context.Background(), args)
}
