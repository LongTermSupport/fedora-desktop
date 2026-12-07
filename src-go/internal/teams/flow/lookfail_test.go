package flow

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// unlookable is a LookPath that cannot look at a PATH entry while it looks for prog (a
// permission error, not "not found"), and finds every other program.
func unlookable(prog string) func(string) (string, error) {
	return func(name string) (string, error) {
		if name == prog {
			return "", &fs.PathError{Op: "stat", Path: "/opt/bin/" + name, Err: fs.ErrPermission}
		}
		return "/usr/bin/" + name, nil
	}
}

func TestAFailedLookForGumOrFzfIsNotTakenAsNotInstalled(t *testing.T) {
	for _, tool := range []string{"gum", "fzf"} {
		t.Run(tool, func(t *testing.T) {
			r := newKit(t)
			r.kit.LookPath = unlookable(tool)
			need := r.kit.NeedGum
			if tool == "fzf" {
				need = r.kit.NeedFzf
			}
			code, ok := ExitCodeOf(need())
			if !ok || code != term.ExitFailure {
				t.Fatalf("exit %v %v", code, ok)
			}
			out := r.ErrOut.String()
			if !strings.Contains(out, "could not look for "+tool+": ") || !strings.Contains(out, "permission denied") {
				t.Fatalf("stderr %q does not say the look failed and why", out)
			}
			if strings.Contains(out, "not installed") {
				t.Fatalf("stderr %q calls a failed look 'not installed'", out)
			}
		})
	}
}
