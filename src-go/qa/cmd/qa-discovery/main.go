// Command qa-discovery prints the files a QA gate reads: the repo-owned shell scripts, Python
// files and Python templates git would publish, and the tracked files a gate measures its
// coverage against. It is a QA tool, not deployed anywhere; the gates ask
// src-go/qa/internal/repofiles for the same lists directly.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/repofiles"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/discovery"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if cmdmain.RefuseClosedStdout() {
		return int(discovery.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return int(discovery.Fail(stderr, fmt.Errorf("working directory: %w", err)))
	}
	return int(discovery.Main(args, repofiles.Env(stdout, stderr, cwd, proc.OS{})))
}
