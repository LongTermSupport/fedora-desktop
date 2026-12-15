package main

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// --help is answered before anything is measured or run, so the real main can be driven in a
// test without touching the machine.
func TestRunAnswersHelpWithoutRunningAnything(t *testing.T) {
	if code := run([]string{"--help"}); code != term.ExitOK {
		t.Fatalf("--help exit %d", code)
	}
}

func TestRunRefusesAMissingThreshold(t *testing.T) {
	if code := run(nil); code != term.ExitUsage {
		t.Fatalf("no threshold exit %d, want the usage code", code)
	}
}
