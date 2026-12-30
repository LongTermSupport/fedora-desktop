package main

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmaintest"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/discovery"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the listing, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}, os.Stdout, os.Stderr) }, int(discovery.ExitCannotRun))
}
