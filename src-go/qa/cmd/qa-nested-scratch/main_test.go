package main

import (
	"os"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/qa/internal/cmdmaintest"
	"github.com/LongTermSupport/fedora-desktop/src-go/qa/nestedscratch"
)

func TestMain(m *testing.M) { os.Exit(cmdmaintest.Main(m)) }

func TestClosedStdoutIsRefused(t *testing.T) {
	cmdmaintest.RefusesClosedStdout(t, func() int { return run([]string{"--help"}) }, int(nestedscratch.ExitCannotRun))
}

func TestHelpIsAnswered(t *testing.T) {
	if code := run([]string{"--help"}); code != int(nestedscratch.ExitOK) {
		t.Fatalf("exit %d", code)
	}
}
