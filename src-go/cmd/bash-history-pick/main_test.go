package main

import (
	"bytes"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/historypick"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// TestRunWiresTheEnvironmentAndTheFileMarker: the command reads fzf's environment and keeps a
// real marker file.
func TestRunWiresTheEnvironmentAndTheFileMarker(t *testing.T) {
	marker := t.TempDir() + "/m"
	t.Setenv(historypick.MarkerEnv, marker)
	t.Setenv("FZF_QUERY", "git st")
	t.Setenv("FZF_POS", "1")
	t.Setenv("FZF_MATCH_COUNT", "2")
	var out, errOut bytes.Buffer
	if code := run([]string{"down"}, &out, &errOut); code != term.ExitOK {
		t.Fatalf("run down = %v stderr=%q", code, errOut.String())
	}
	if out.String() != "change-pointer("+historypick.PointerMatch+")+change-prompt("+historypick.PromptMatch+")" {
		t.Errorf("run down printed %q", out.String())
	}
	moved, err := historypick.FileMarker{}.Exists(marker)
	if err != nil || !moved {
		t.Errorf("marker after down: %v, %v; want set", moved, err)
	}
}

func TestRunRefusesNoVerb(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != term.ExitUsage || out.Len() != 0 {
		t.Errorf("run with no verb = %v out=%q", code, out.String())
	}
}
