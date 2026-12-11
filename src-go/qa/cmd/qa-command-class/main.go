// Command qa-command-class is the machine-only command name gate (Plan 00286): every command
// installed into a PATH directory declares HUMAN, MACHINE or BOTH in src-go/command-classes.tsv,
// and a MACHINE one is named _<family>-<name>. It is a QA tool, not deployed anywhere;
// scripts/qa-command-class.bash builds and runs it.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/commandclass"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(commandclass.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(commandclass.ExitCannotRun)
	}
	return int(commandclass.Main(args, newEnv(os.Stdout, os.Stderr, cwd)))
}

// newEnv is the command's view of the machine: the real file system.
func newEnv(stdout, stderr io.Writer, cwd string) commandclass.Env {
	return commandclass.Env{
		Stdout:   stdout,
		Stderr:   stderr,
		Cwd:      cwd,
		Resolve:  filepath.EvalSymlinks,
		ReadFile: os.ReadFile,
		DirFS:    os.DirFS,
	}
}
