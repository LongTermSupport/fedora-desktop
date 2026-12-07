// Command ccy-teams creates, applies and removes agent teams on this desktop.
package main

import (
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccycheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/config"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func main() {
	os.Exit(int(run(os.Args[1:], os.Getenv, os.ReadFile, os.Stderr)))
}

// run refuses a checkout the play did not record: without it every path is relative to the
// working directory, so a run in another checkout would act on that checkout.
func run(args []string, getenv func(string) string, readFile func(string) ([]byte, error), stderr io.Writer) term.ExitCode {
	root, err := ccycheckout.Read(readFile, getenv)
	if err != nil {
		t := &term.Term{Err: stderr, IsTerminal: term.FileIsTerminal, Getenv: getenv}
		t.PrintError("ccy-teams: " + err.Error())
		return term.ExitFailure
	}
	return teams.NewAppFor(config.Load(root, getenv), args).Run(args)
}
