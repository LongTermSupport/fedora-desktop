// Command qa-plan-coherence is the Plan 00069 gate: no PLAN.md task list holds a ticked task with
// an open child, or an open task whose body says DEFERRED. It is a QA tool, not deployed anywhere;
// scripts/qa-plan-coherence.bash builds and runs it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/plancoherence"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(plancoherence.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(plancoherence.ExitCannotRun)
	}
	env := plancoherence.Env{
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Cwd:     cwd,
		Resolve: filepath.EvalSymlinks,
		Open:    os.DirFS,
	}
	return int(plancoherence.Main(args, env))
}
