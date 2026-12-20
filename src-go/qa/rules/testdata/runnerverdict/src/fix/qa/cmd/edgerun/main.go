// Command edgerun runs its child in the function it hands straight to os.Exit: run is the
// command's exit edge and also where the child is started.
package main

import (
	"context"
	"os"

	"fix/qa/internal/proc"
)

// runner is the command's runner.
var runner proc.Runner

func main() {
	os.Exit(run())
}

// run starts the child and returns 127 when it could not be started, the child's own code
// otherwise. LIMIT of the edge narrowing: run's call is given to os.Exit straight, so run is the
// command's exit edge and its 127 is spared. At a command's own exit edge the code is the
// command's documented contract for that verdict, and its readers read that contract; only a
// child run in a function the edge calls through a local (edgelock's runCommand) stays flagged.
func run() int {
	res, err := runner.Run(context.Background(), proc.Cmd{Argv: os.Args[1:]})
	if err != nil {
		return 127
	}
	return res.Code
}
