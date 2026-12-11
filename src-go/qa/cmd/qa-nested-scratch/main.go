// Command qa-nested-scratch refuses a commit that adds tool scratch under a nested untracked/
// directory or a file over 5 MiB. It is a QA tool, not deployed anywhere; scripts/qa-nested-scratch.bash
// builds and runs it for the pre-commit and pre-push hooks, qa-changed and the full gate.
package main

import (
	"fmt"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/nestedscratch"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(nestedscratch.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(nestedscratch.ExitCannotRun)
	}
	env := nestedscratch.Env{Stdout: os.Stdout, Stderr: os.Stderr, Stdin: os.Stdin, Cwd: cwd, Run: proc.OS{}}
	return int(nestedscratch.Main(args, env))
}
