package consumer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestACheckoutThatCannotBeLookedAtIsRefusedWithTheReason(t *testing.T) {
	w := newWorld(t)
	w.root = filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(w.root, w.root); err != nil {
		t.Fatal(err)
	}
	w.wantCode(w.run(), term.ExitFailure)
	w.wantErr("symbolic links")
}
