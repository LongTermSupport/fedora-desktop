package toolchain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// teamchatInstall is the task file that links the managed admin command at /usr/local/sbin, for
// play-teamchat.yml and play-claude-yolo.yml. A login user's PATH puts /usr/local/bin first, so a
// copy of the same name there shadows the managed one (issue #632): the install owns the name, so
// it declares the stray absent before it links.
const teamchatInstall = "tasks/teamchat-release-install.yml"

func TestTheTeamchatPlayRemovesAStrayAdminCommandBeforeLinking(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), teamchatInstall))
	if err != nil {
		t.Fatal(err)
	}
	var tasks []struct {
		Name string `yaml:"name"`
		File struct {
			Path  string `yaml:"path"`
			State string `yaml:"state"`
		} `yaml:"ansible.builtin.file"`
	}
	if err = yaml.Unmarshal(data, &tasks); err != nil {
		t.Fatal(err)
	}
	removed, linked := -1, -1
	for i, task := range tasks {
		if strings.HasPrefix(task.File.Path, "/usr/local/bin/teamchat-admin") && task.File.State == "absent" {
			removed = i
		}
		if task.Name == "Link the Admin Program" {
			linked = i
		}
	}
	if removed < 0 {
		t.Fatalf("%s does not declare /usr/local/bin/teamchat-admin absent: a stray there shadows the managed command", teamchatInstall)
	}
	if linked >= 0 && removed > linked {
		t.Errorf("the stray is removed at task %d, after the link at task %d", removed, linked)
	}
}
