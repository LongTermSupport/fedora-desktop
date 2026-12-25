package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A launcher (gio launch, xdg-open, gtk-launch, setsid -f) returns while the program it starts
// runs on with its output streams, so each stream must be a file: anything else is a pipe the
// run waits on. The fixtures are the defect (the reopen's captured gio launch), the sweep's
// io.Discard, an interface stream, a buffer, one stream assigned later, a wrapped launcher, and
// the clean forms beside them (files in the literal or assigned, gio mime, setsid -w).
func TestLauncherOutput(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "launcheroutput")
	analysistest.Run(t, root, LauncherOutput, "fix/internal/launch")
}
