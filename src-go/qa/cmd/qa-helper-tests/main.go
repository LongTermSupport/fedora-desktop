// Command qa-helper-tests runs the helper unit tests (tests/helpers/**/test_*.py) and refuses to
// call a run a pass unless it can prove which tests ran. It is a QA tool, not deployed anywhere;
// scripts/qa-helper-tests.bash builds and runs it.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/helpertests"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(helpertests.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(helpertests.ExitCannotRun)
	}
	return int(helpertests.Main(args, newEnv(os.Stdout, os.Stderr, cwd)))
}

// newEnv is the command's view of the machine: the real file system, the shared discovery for the
// tracked tests, and the real process seam.
func newEnv(stdout, stderr io.Writer, cwd string) helpertests.Env {
	return helpertests.Env{
		Stdout:  stdout,
		Stderr:  stderr,
		Cwd:     cwd,
		Resolve: filepath.EvalSymlinks,
		Open:    os.DirFS,
		Tracked: tracked,
		Runner:  proc.OS{},
	}
}

// tracked is the shared discovery's tracked-helper-tests list (git's index, less deleted files),
// repository-relative. The discovery bounds its own git processes.
func tracked(root string) ([]string, error) {
	rels, err := repofiles.List(proc.OS{}, root, "tracked-helper-tests")
	if err != nil {
		return nil, fmt.Errorf("discovery of the tracked helper tests failed: %w", err)
	}
	return rels, nil
}
