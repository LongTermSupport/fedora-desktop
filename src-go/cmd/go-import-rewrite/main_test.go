package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestRunRewritesThroughTheCommand(t *testing.T) {
	root := t.TempDir()
	for rel, text := range map[string]string{
		"go.mod": "module example.com/app\n",
		"a.go":   "package app\n\nimport \"example.com/app/internal/clock\"\n\nvar _ = clock.Now\n",
	} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := run([]string{"--root", root, "--map", "example.com/app/internal/clock=example.com/kit/clock"}, &out, &errOut)
	if code != term.ExitOK || out.String() != "a.go\n" {
		t.Fatalf("exit %d, stdout %q, stderr %s", code, out.String(), errOut.String())
	}
	body, err := os.ReadFile(filepath.Join(root, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"example.com/kit/clock"`) {
		t.Fatalf("a.go: %s", body)
	}
}

func TestRunRefusesBadUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--nope"}, &out, &errOut); code != term.ExitUsage {
		t.Fatalf("exit %d, stderr %s", code, errOut.String())
	}
}
