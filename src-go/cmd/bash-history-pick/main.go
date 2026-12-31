// Command bash-history-pick is _bash-history-pick, the Ctrl+R history picker's Down and Up: it
// keeps the typed query as the starting row (internal/historypick). fzf runs it through a key's
// transform and obeys what it prints.
package main

import (
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/historypick"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// exit ends the process; a test swaps it so main can run without ending the test.
var exit = os.Exit

func main() {
	exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}

func run(args []string, stdout, stderr io.Writer) term.ExitCode {
	return historypick.App{
		Getenv: os.Getenv,
		Marker: historypick.FileMarker{},
		Stdout: stdout,
		Stderr: stderr,
	}.Run(args)
}
