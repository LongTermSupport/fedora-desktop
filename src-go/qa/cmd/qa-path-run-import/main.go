// Command qa-path-run-import is the gate for the rule in .semgrep/path-run-import.yml: a Python
// file with a __main__ block that imports this repository's helpers or tests package before
// putting the checkout root on sys.path, so a run by path fails. It is a QA tool, not deployed
// anywhere; scripts/qa-path-run-import.bash builds and runs it. The engine is the sttrules
// package's, run with the PathRunImport spec.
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
	return int(sttrules.PathRunImport.Main(args, env))
}
