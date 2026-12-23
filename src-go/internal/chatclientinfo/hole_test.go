package chatclientinfo

// The play installs the command where the docs say. The deny-rule half of the hole's test (the
// rules still refuse every route into a chat client's sandbox, and only this command's own
// invocation passes them, R82, Plan 00265) left with the cc-teams settings it judges: it is the
// ccy repository's, from release v0.1.25 (Plan 00270 Task 4.3).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	repoRoot   = "../../.."
	deployPlay = "playbooks/imports/play-claude-yolo.yml"
)

func TestThePlayInstallsTheCommandWhereTheDocsSay(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot, deployPlay))
	if err != nil {
		t.Fatal(err)
	}
	block := "go_command_name: " + filepath.Base(InstallPath) + "\n        go_command_dest: " + InstallPath + "\n"
	if !strings.Contains(string(data), block) {
		t.Errorf("%s does not build %s into %s", deployPlay, filepath.Base(InstallPath), InstallPath)
	}
}
