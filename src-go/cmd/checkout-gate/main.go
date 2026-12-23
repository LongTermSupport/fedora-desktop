// Command checkout-gate refuses a run of plays from a checkout that is dirty, or not level with
// its upstream after a fetch; --force runs anyway. run.bash runs it before any play it runs.
// The judgement is internal/checkoutgate's.
package main

import (
	"context"
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/checkoutgate"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostgit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

func run(args []string, stdout, stderr io.Writer) term.ExitCode {
	return checkoutgate.App{Git: hostgit.New(execx.OS{}), Stdout: stdout, Stderr: stderr}.Run(context.Background(), args)
}
