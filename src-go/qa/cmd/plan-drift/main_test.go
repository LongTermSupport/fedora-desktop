package main

import (
	"os"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/plandrift"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

// A closed stdout cannot carry the report, so the command refuses to run.
func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(plandrift.ExitCannotRun))
}

func TestRunDispatchesThroughTheCommand(t *testing.T) {
	if code := run([]string{"--help"}); code != int(plandrift.ExitOK) {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}); code != int(plandrift.ExitCannotRun) {
		t.Fatalf("--nope: exit %d", code)
	}
	// Outside a repository git cannot answer, and that is a failure, never "no drift".
	if code := run([]string{"--root", t.TempDir()}); code != int(plandrift.ExitCannotRun) {
		t.Fatalf("not a repository: exit %d", code)
	}
}
