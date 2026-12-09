package checkoutguards

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatsweep"
)

// The service runs ccy-teams where play-claude-yolo.yml installs it, and that play writes what
// `seats units` prints and runs the timer.
func TestThePlayInstallsWhatTheSeatSweepUnitsName(t *testing.T) {
	data, err := os.ReadFile("../../../playbooks/imports/play-claude-yolo.yml")
	if err != nil {
		t.Fatal(err)
	}
	play := string(data)
	for _, want := range []string{
		`ccy_command_dest: "/home/{{ user_login }}/.local/bin/ccy-teams"`,
		`argv: ["/home/{{ user_login }}/.local/bin/ccy-teams", seats, units, list]`,
		`argv: ["/home/{{ user_login }}/.local/bin/ccy-teams", seats, units, print,`,
		"name: " + seatsweep.TimerName + "\n        scope: user\n        enabled: true\n        state: started\n",
	} {
		if !strings.Contains(play, want) {
			t.Errorf("play-claude-yolo.yml lacks %q", want)
		}
	}
	service := seatsweep.Units()[0]
	if service.Name != seatsweep.ServiceName || !strings.Contains(service.Text, "ExecStart=%h/.local/bin/ccy-teams ") {
		t.Fatal("the service does not run the ccy-teams the play installs")
	}
}
