package rclonecache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// A TARGET that is no directory is a mount name; one that cannot be looked at is neither, and
// the run says so instead of searching the mounts for a name that is a path.
func TestTargetThatCannotBeLookedAtIsRefused(t *testing.T) {
	w := newWorld(t)
	w.mount("12", "gdrive:", "gdrive", "--rc-addr=localhost:5572")
	w.stats("localhost:5572", statsJSON)
	loop := filepath.Join(w.root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(loop, "dir")
	if code := w.run(target); code != term.ExitFailure {
		t.Fatalf("exit %d, want %d; stdout:\n%s", code, term.ExitFailure, w.out.String())
	}
	if got := w.errOut.String(); !strings.Contains(got, target+" cannot be looked at") {
		t.Errorf("stderr %q does not say the target cannot be looked at", got)
	}
	if w.out.Len() != 0 {
		t.Errorf("a refused target printed %q", w.out.String())
	}
}

func TestTargetThatIsNotThereIsAName(t *testing.T) {
	w := newWorld(t)
	w.mount("12", "gdrive:", "gdrive", "--rc-addr=localhost:5572")
	w.stats("localhost:5572", statsJSON)
	w.cwd = w.home
	if code := w.run("gdrive"); code != term.ExitOK {
		t.Fatalf("exit %d; stderr %q", code, w.errOut.String())
	}
}
