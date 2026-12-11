package main

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// --help is answered before anything is run or any sudo is asked for, so the real main can be
// driven in a test without touching the machine.
func TestRunAnswersHelpWithoutRunningAnything(t *testing.T) {
	if code := run([]string{"--help"}); code != term.ExitOK {
		t.Fatalf("--help exit %d", code)
	}
}

func TestRunRefusesAnArgumentItDoesNotKnow(t *testing.T) {
	if code := run([]string{"--in", "5"}); code != term.ExitUsage {
		t.Fatalf("an unknown argument exit %d, want the usage code", code)
	}
}
