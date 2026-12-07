package main

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccycheckout"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func noEnv(string) string { return "" }

func recorded(string) ([]byte, error) { return []byte("/checkout\n"), nil }

func TestRunDispatchesThroughTheApp(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"--help"}, noEnv, recorded, &stderr); code != term.ExitOK {
		t.Fatalf("--help: exit %d", code)
	}
	if code := run([]string{"--nope"}, noEnv, recorded, &stderr); code != term.ExitUsage {
		t.Fatalf("--nope: exit %d", code)
	}
}

func TestRunRefusesAnUnrecordedCheckout(t *testing.T) {
	var stderr bytes.Buffer
	missing := func(string) ([]byte, error) { return nil, fs.ErrNotExist }
	if code := run([]string{"--help"}, noEnv, missing, &stderr); code != term.ExitFailure {
		t.Fatalf("no record: exit %d, want %d", code, term.ExitFailure)
	}
	for _, want := range []string{ccycheckout.File, "play-claude-yolo.yml"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("the error does not name %q: %q", want, stderr.String())
		}
	}
}
