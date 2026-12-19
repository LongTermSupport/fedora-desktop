package ansible

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Go command build is a command task, which --check skips, so the install that copies its
// binary must be skipped too or a dry run on a host that never built the command fails (#694).
func TestTheGoCommandInstallIsSkippedInCheckMode(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "tasks", "build-go-command.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, install, found := strings.Cut(string(body), "- name: Install the {{ go_command_name }} Command")
	if !found {
		t.Fatal("tasks/build-go-command.yml has no install task")
	}
	if next := strings.Index(install, "\n- name:"); next >= 0 {
		install = install[:next]
	}
	if !strings.Contains(install, "when: not ansible_check_mode") {
		t.Fatal("the install copies a binary the skipped build never made under --check; add when: not ansible_check_mode")
	}
}
