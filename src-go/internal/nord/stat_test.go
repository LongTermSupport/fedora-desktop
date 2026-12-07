package nord

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// A config that cannot be looked at is an error naming it, not a config left out of the list.
func TestListRefusesAConfigThatCannotBeLookedAt(t *testing.T) {
	w := newWorld(t)
	w.config("home.ovpn")
	loop := filepath.Join(w.home, ".config/nordvpn/configs/loop.ovpn")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.run("list"), term.ExitFailure)
	w.wantErr("nord: cannot look at the config ~/.config/nordvpn/configs/loop.ovpn", "symbolic links")
	if w.stdout.Len() != 0 {
		t.Errorf("stdout %q", w.stdout.String())
	}
}
