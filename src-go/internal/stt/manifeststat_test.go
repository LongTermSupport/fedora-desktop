package stt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// A folder with no manifest is not a recording; one whose manifest cannot be looked at (a
// symbolic-link loop here) is neither that nor a recording, and the run refuses it by name.
func TestAManifestThatCannotBeLookedAtIsRefused(t *testing.T) {
	for name, args := range map[string]func(w *world, folder string) []string{
		"named directly":    func(_ *world, folder string) []string { return []string{"--list", folder} },
		"found in a folder": func(w *world, _ string) []string { return []string{"--list", w.root} },
	} {
		w := newWorld(t)
		folder := filepath.Join(w.root, "dictation-1")
		if err := os.Mkdir(folder, 0o750); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(folder, manifestName)
		if err := os.Symlink(manifest, manifest); err != nil {
			t.Fatal(err)
		}
		wantCode(t, w.run(args(w, folder)...), term.ExitFailure, w)
		if got := w.stderr.String(); !strings.Contains(got, manifest+" cannot be looked at") {
			t.Errorf("%s: stderr %q does not say the manifest cannot be looked at", name, got)
		}
		if w.stdout.Len() != 0 {
			t.Errorf("%s: a refused folder was listed: %q", name, w.stdout.String())
		}
	}
}

func TestAFolderWithNoManifestIsScannedNotRefused(t *testing.T) {
	w := newWorld(t)
	if err := os.Mkdir(filepath.Join(w.root, "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.run("--list", w.root), term.ExitOK, w)
}
