package sessprobe_test

import (
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessprobe"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// Plan 00265 R86: a ccy session with no container is either at ccy's startup prompts (its
// launcher still runs) or stopped (nothing of ccy runs in it); the two are told apart.
func TestSessionLaunchersFindsTheLauncherInEachSessionsTree(t *testing.T) {
	ps := procs(t, "100 1 bash\n"+
		"110 100 bash /var/local/claude-yolo/claude-yolo.bash --teams alpha\n"+
		"200 1 bash\n"+
		"300 1 /var/local/claude-yolo/claude-yolo\n"+
		"400 1 bash\n"+
		"410 400 vim notes-about-claude-yolo.txt\n"+
		"500 1 bash\n"+
		"510 500 podman run --name c claude-yolo:latest\n")
	got := sessprobe.SessionLaunchers([]tmuxccy.Pane{
		{Session: "ccy-starting", PID: 100},
		{Session: "ccy-stopped", PID: 200},
		{Session: "ccy-front", PID: 300},
		{Session: "ccy-editing", PID: 400},
		{Session: "ccy-image-only", PID: 500},
	}, ps)
	want := map[string]bool{"ccy-starting": true, "ccy-front": true}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for s := range want {
		if !got[s] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
