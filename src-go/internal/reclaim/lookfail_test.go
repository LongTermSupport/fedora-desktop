package reclaim

import (
	"io/fs"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// failLook makes the PATH look for prog fail as an unreadable PATH entry does: not "not found".
func (w *world) failLook(prog string) string {
	w.lookFails = map[string]error{prog: &fs.PathError{Op: "stat", Path: "/opt/bin/" + prog, Err: fs.ErrPermission}}
	return "could not look for " + prog + ": stat /opt/bin/" + prog + ": permission denied"
}

// A look that failed is never "not installed": the action refuses and says why.
func TestFailedLookRefusesTheAction(t *testing.T) {
	for name, tc := range map[string]struct {
		prog, menu string
		installed  []string
		not        string // what must not be said or run
	}{
		"flatpak":    {"flatpak", "7", nil, "flatpak is not installed"},
		"journalctl": {"journalctl", "5", nil, "journalctl is not available"},
		"sudo":       {"sudo", "5", []string{"journalctl"}, "sudo is not installed"},
		"engines":    {"podman", "6", nil, "Neither podman nor docker is installed"},
		"trash":      {"trash-empty", "9", nil, "trash"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			want := w.failLook(tc.prog)
			w.install(tc.installed...)
			w.answer([]string{"journalctl", "--disk-usage"}, "journals take 1G\n", 0)
			if tc.prog == "sudo" {
				w.typed(tc.menu, "", "y", "q")
			} else {
				w.typed(tc.menu, "q")
			}
			wantCode(t, w.run(), term.ExitFailure)
			w.wantErr(want)
			w.wantNoErr(tc.not + ".")
			if w.ran(tc.prog) {
				t.Errorf("ran %s after its look failed", tc.prog)
			}
		})
	}
}

// The menu note beside an item shows the failure, not "absent".
func TestFailedLookShowsInMenuNotes(t *testing.T) {
	w := newWorld(t)
	want := w.failLook("flatpak")
	w.typed("q")
	wantCode(t, w.run(), term.ExitOK)
	w.wantErr(want)
	w.wantNoErr("(flatpak absent)")
	w.wantErr("(could not look for flatpak)")
}

// The biggest-directories action does not fall back to du when ncdu could not be looked for.
func TestFailedLookOfNcduDoesNotFallBack(t *testing.T) {
	w := newWorld(t)
	want := w.failLook("ncdu")
	w.typed("1", "", "q")
	wantCode(t, w.run(), term.ExitFailure)
	w.wantErr(want)
	w.wantNoErr("ncdu is not installed")
	if w.ran("du ") {
		t.Error("fell back to du after ncdu's look failed")
	}
}

// The report says the failed look and does not treat the report as complete.
func TestFailedLookInReport(t *testing.T) {
	w := newWorld(t)
	want := w.failLook("journalctl")
	w.answer([]string{"df", "-h", "-x"}, "Mounted on  Size\n/  100G\n", 0)
	w.answer([]string{"du", "-s", "-B1"}, "4096\tsomewhere\n", 0)
	wantCode(t, w.run("report"), term.ExitFailure)
	w.wantErr(want)
	w.wantNoErr("journalctl not present")
}
