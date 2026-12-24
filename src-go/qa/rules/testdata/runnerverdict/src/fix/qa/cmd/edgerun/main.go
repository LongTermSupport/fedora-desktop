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
// otherwise. Its call is given to os.Exit straight, but it reads the runner's result itself, so
// its 127 stands beside the child's own 127 for whoever reads the command's exit.
func run() int {
	res, err := runner.Run(context.Background(), proc.Cmd{Argv: os.Args[1:]})
	if err != nil {
		return 127 // want `127, a value the runner decided`
	}
	return res.Code
}
