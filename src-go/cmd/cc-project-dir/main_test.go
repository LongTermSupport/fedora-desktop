package main

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestRunDispatchesThroughTheApp(t *testing.T) {
	recorded := func() (string, error) { return "/checkout", nil }
	if code := run([]string{"--help"}, recorded); code != term.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}, recorded); code != term.ExitUsage {
		t.Fatalf("--nope: exit %d", code)
	}
	if code := run(nil, func() (string, error) { return "", errors.New("not recorded") }); code != term.ExitFailure {
		t.Fatalf("no recorded checkout: exit %d", code)
	}
}
