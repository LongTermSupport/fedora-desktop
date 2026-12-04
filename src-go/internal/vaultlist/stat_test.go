package vaultlist

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestACheckoutThatCannotBeLookedAtIsRefusedWithTheReason(t *testing.T) {
	w := newWorld(t, "")
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	env := w.env("")
	env.Getenv = func(string) string { return loop }
	if code := (App{Env: env}).Run(context.Background(), []string{"add", "x"}); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.err.String(), "symbolic links") {
		t.Errorf("stderr %q lacks the reason", w.err.String())
	}
}
