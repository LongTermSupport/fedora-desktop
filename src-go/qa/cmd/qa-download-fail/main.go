// Command qa-download-fail is the rule download-without-fail: a curl whose output is run or
// installed must be told to fail on an HTTP error. It is a QA tool, not deployed anywhere;
// scripts/qa-download-fail.bash builds and runs it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/downloadfail"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(downloadfail.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(downloadfail.ExitCannotRun)
	}
	return int(downloadfail.Main(args, downloadfail.Env{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Cwd:     cwd,
		Resolve: filepath.EvalSymlinks,
		Open:    os.DirFS,
		List:    func(root, name string) ([]string, error) { return repofiles.List(proc.OS{}, root, name) },
	}))
}
