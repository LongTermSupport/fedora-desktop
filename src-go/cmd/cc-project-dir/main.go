// Command cc-project-dir prints the directory host cc starts its session in: the top of the
// git work tree it was run in, or, offered and accepted, the fedora-desktop checkout.
package main

import (
	"context"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccproject"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccycheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func main() {
	os.Exit(int(run(os.Args[1:], func() (string, error) { return ccycheckout.Read(os.ReadFile, os.Getenv) })))
}

func run(args []string, checkout func() (string, error)) term.ExitCode {
	return ccproject.NewApp(checkout).Run(context.Background(), args)
}
