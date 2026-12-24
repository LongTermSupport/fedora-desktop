package main

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func TestRunHelps(t *testing.T) {
	if code := run([]string{"--help"}); code != term.ExitOK {
		t.Errorf("exit %d", code)
	}
}
