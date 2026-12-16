package toolchain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// teamchatPlay is the play that links the managed admin command at /usr/local/sbin. A login
// user's PATH puts /usr/local/bin first, so a copy of the same name there shadows the managed
// one (issue #632): the play owns the name, so it declares the stray absent before it links.
const teamchatPlay = "playbooks/imports/play-teamchat.yml"

func TestTheTeamchatPlayRemovesAStrayAdminCommandBeforeLinking(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), teamchatPlay))
	if err != nil {
		t.Fatal(err)
	}
	var plays []struct {
		Tasks []struct {
			Name string `yaml:"name"`
			File struct {
				Path  string `yaml:"path"`
				State string `yaml:"state"`
			} `yaml:"ansible.builtin.file"`
		} `yaml:"tasks"`
	}
	if err = yaml.Unmarshal(data, &plays); err != nil {
		t.Fatal(err)
	}
	removed, linked := -1, -1
	for _, play := range plays {
		for i, task := range play.Tasks {
			if strings.HasPrefix(task.File.Path, "/usr/local/bin/teamchat-admin") && task.File.State == "absent" {
				removed = i
			}
			if task.Name == "Link the Admin Program" {
				linked = i
			}
		}
	}
	if removed < 0 {
		t.Fatalf("%s does not declare /usr/local/bin/teamchat-admin absent: a stray there shadows the managed command", teamchatPlay)
	}
	if linked >= 0 && removed > linked {
		t.Errorf("the stray is removed at task %d, after the link at task %d", removed, linked)
	}
}
