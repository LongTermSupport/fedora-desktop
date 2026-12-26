// Command qa-proc-read-shell is the shell half of the rule proc-read-ends-with-process: a script
// that reads a process's file under /proc takes the status that says the process has ended. It is
// a QA tool, not deployed anywhere; scripts/qa-proc-read-shell.bash builds and runs it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/procreadshell"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(procreadshell.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(procreadshell.ExitCannotRun)
	}
	return int(procreadshell.Main(args, procreadshell.Env{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Cwd:     cwd,
		Resolve: filepath.EvalSymlinks,
		Open:    os.DirFS,
		List:    func(root, name string) ([]string, error) { return repofiles.List(proc.OS{}, root, name) },
	}))
}
