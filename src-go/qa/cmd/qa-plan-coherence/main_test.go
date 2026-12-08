package main

import (
	"os"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/plancoherence"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(plancoherence.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(plancoherence.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
}

// A closed stdout cannot carry the verdict, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(plancoherence.ExitCannotRun))
}
