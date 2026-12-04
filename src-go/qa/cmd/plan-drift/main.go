// Command plan-drift is the plan drift detector (Plan 00284): it reports each plan another
// long-lived line holds a newer copy of. It is not deployed anywhere; scripts/plan-drift.bash
// builds and runs it, for a coordinator before dispatching a plan and for the session-start
// handler .claude/hooks/handlers/session_start/plan_drift.py.
package main

import (
	"fmt"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/plandrift"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(plandrift.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(plandrift.ExitCannotRun)
	}
	return int(plandrift.Main(args, plandrift.Env{Stdout: os.Stdout, Stderr: os.Stderr, Cwd: cwd, Git: plandrift.OSGit}))
}
