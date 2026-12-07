package login

import (
	"context"
	"io/fs"
	"strings"
	"testing"
)

// A PATH entry that cannot be looked at is a failed look, not an absent tool: the offer to copy
// the password is not made, and the failure is said as such, never as "not installed".
func TestAFailedLookForAClipboardToolIsNotTakenAsNotInstalled(t *testing.T) {
	for _, tool := range []string{"wl-copy", "wl-paste", "gsettings"} {
		t.Run(tool, func(t *testing.T) {
			h := newRig(t)
			h.passwordable()
			h.copiable("a-new-password")
			h.l.Kit.LookPath = func(name string) (string, error) {
				if name == tool {
					return "", &fs.PathError{Op: "stat", Path: "/opt/bin/" + name, Err: fs.ErrPermission}
				}
				return "/usr/bin/" + name, nil
			}
			h.Script.Fzf = []string{"|EXIT"}
			snap := h.pass(t)
			if _, err := h.l.PasswordRow(context.Background(), snap, h.row(t, snap, "owner")); err != nil {
				t.Fatal(err)
			}
			out := h.ErrOut.String()
			if !strings.Contains(out, "could not look for "+tool+": ") || !strings.Contains(out, "permission denied") {
				t.Fatalf("stderr %q does not say the look failed and why", out)
			}
			if strings.Contains(out, tool+" is not installed") {
				t.Fatalf("stderr %q calls a failed look 'not installed'", out)
			}
			if h.Fake.Called("wl-copy") {
				t.Fatalf("the copy was offered after a failed look: %v", h.Fake.Calls())
			}
		})
	}
}
