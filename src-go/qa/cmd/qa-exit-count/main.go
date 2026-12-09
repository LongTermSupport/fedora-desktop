// Command qa-exit-count is the gate for the rule in .semgrep/exit-count.yml: Python that hands rpm
// a list of arguments and reads its exit status, the number of them that failed, as a fixed code.
// It is a QA tool, not deployed anywhere; scripts/qa-exit-count.bash builds and runs it. The
// engine is the sttrules package's, run with the ExitCount spec.
package main

import (
	"fmt"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/sttrules"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(sttrules.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(sttrules.ExitCannotRun)
	}
	env := sttrules.Env{Stdout: os.Stdout, Stderr: os.Stderr, Cwd: cwd, Runner: proc.OS{}}
	return int(sttrules.ExitCount.Main(args, env))
}
