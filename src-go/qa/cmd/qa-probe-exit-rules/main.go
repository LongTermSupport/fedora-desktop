// Command qa-probe-exit-rules is the gate for the rule probe-exit-read-as-answer (shell and
// Python halves): a probe whose answer is read from its exit status alone, where a non-zero
// status the probe or its carrier also gives for its own failure is read as the negative
// answer. It is a QA tool, not deployed anywhere; scripts/qa-probe-exit-rules.bash builds and
// runs it.
package main

import (
	"fmt"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmain"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/proc"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/probeexitrules"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if cmdmain.RefuseClosedStdout() {
		return int(probeexitrules.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(probeexitrules.ExitCannotRun)
	}
	env := probeexitrules.Env{Stdout: os.Stdout, Stderr: os.Stderr, Cwd: cwd, Runner: proc.OS{}}
	return int(probeexitrules.Main(args, env))
}
