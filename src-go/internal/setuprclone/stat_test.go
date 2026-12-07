package setuprclone

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

func TestACheckoutThatCannotBeLookedAtIsRefusedWithTheReason(t *testing.T) {
	w := newWorld(t)
	loop := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	w.env["SETUP_RCLONE_ROOT"] = loop
	w.wantCode(w.run(), term.ExitFailure)
	w.wantErr("symbolic links")
}
