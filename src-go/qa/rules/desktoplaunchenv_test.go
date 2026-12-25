package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A desktop application (gio launch or open, xdg-open, gtk-launch, flatpak run) is started for
// the person at the desktop, so it gets the desktop session's environment and nothing of the
// caller's: a deploy or an agent that starts it would hand it the agent's token (issue #587).
// The fixtures are the defect (the reopen's gio launch behind a user scope), an environment
// added to the caller's, CleanEnv false or not constant, flatpak run, gio open, and the clean
// forms beside them (CleanEnv true in the literal or assigned, gio mime, flatpak list).
func TestDesktopLaunchEnv(t *testing.T) {
	t.Parallel()
	root := filepath.Join(analysistest.TestData(), "desktoplaunchenv")
	analysistest.Run(t, root, DesktopLaunchEnv, "fix/internal/launch")
}
