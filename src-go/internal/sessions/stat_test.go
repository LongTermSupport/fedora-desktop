package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
)

const loopWhy = "too many levels of symbolic links"

// loopHome makes the home's .config a link to itself, so the restore unit's link cannot be looked
// at: a failure to look, which is not a restore that is off.
func loopHome(h *harness) {
	h.t.Helper()
	if err := os.MkdirAll(h.env["HOME"], 0o750); err != nil {
		h.t.Fatal(err)
	}
	if err := os.Symlink(".config", filepath.Join(h.env["HOME"], ".config")); err != nil {
		h.t.Fatal(err)
	}
}

func TestRestoreSwitchThatCannotBeLookedAtIsRefusedNotTakenForOff(t *testing.T) {
	h := newHarness(t)
	loopHome(h)
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	if !strings.Contains(h.stderr(), loopWhy) || strings.Contains(h.stdout(), "restore is off") {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.stderr())
	}
	h2 := newHarness(t)
	loopHome(h2)
	exitCodeIs(t, h2.run("notify", "going-down", "--minutes", "5"), 1, h2)
	if !strings.Contains(h2.stderr(), loopWhy) {
		t.Fatalf("notify stderr %q", h2.stderr())
	}
}

func TestComposeFilesThatCannotBeLookedAtAreRefusedNotTakenForAbsent(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	rec := registry.Record{Name: "ccy-a", Dir: filepath.Join(root, "loop", "proj"), Prefix: prefixCcy}
	if got := composeUnanswered(rec, ""); !strings.Contains(got, loopWhy) {
		t.Fatalf("composeUnanswered = %q; want the failure to look", got)
	}
}
