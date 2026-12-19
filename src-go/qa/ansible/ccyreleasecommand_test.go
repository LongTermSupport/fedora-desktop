package ansible

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// ccyReleaseCommandTasks is the task file every play imports to install a command from the
// pinned ccy release, whose --check run issue 694 found failing.
var ccyReleaseCommandTasks = filepath.Join("..", "..", "..", "tasks", "ccy-release-command.yml")

// Under ansible-playbook --check the "Ensure the ccy Release Download Directory Exists" task only
// reports that it would create the cache directory, so on a host without it the download that
// follows fails ("Destination ... does not exist") and the copy after that fails for want of the
// downloaded file. Creating the directory is a write, so that task must not run in check mode;
// the download and the copy that reads its result are skipped under --check instead.
func TestTheCcyReleaseDownloadAndInstallAreSkippedInCheckMode(t *testing.T) {
	tasks := ccyReleaseCommandTaskNodes(t)
	for _, prefix := range []string{
		"Download {{ ccy_command_name }}",
		"Install the {{ ccy_command_name }} Command",
	} {
		task := findTaskByPrefix(tasks, prefix)
		if task == nil {
			t.Fatalf("no task named %q... in %s: the test lost the task it guards", prefix, ccyReleaseCommandTasks)
		}
		if !strings.Contains(whenText(mappingValue(task, "when")), "not ansible_check_mode") {
			t.Errorf("task %q... has no `not ansible_check_mode` in its when, so ansible-playbook --check "+
				"runs it on a host whose cache directory the dry run did not create and it fails", prefix)
		}
	}
	dir := findTaskByPrefix(tasks, "Ensure the ccy Release Download Directory Exists")
	if dir == nil {
		t.Fatalf("no directory task in %s: the test lost the task it guards", ccyReleaseCommandTasks)
	}
	if value, plain := boolOf(mappingValue(dir, "check_mode")); plain && !value {
		t.Error("the cache directory task has check_mode: false: creating a directory is a write, " +
			"and a dry run writes nothing")
	}
}

func ccyReleaseCommandTaskNodes(t *testing.T) []*yaml.Node {
	t.Helper()
	return playbookTaskNodes(t, ccyReleaseCommandTasks)
}

// playbookTaskNodes is the tasks that run unasked in a playbook or task file of the repository,
// every play's tasks and the tasks inside a block among them.
func playbookTaskNodes(t *testing.T, path string) []*yaml.Node {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []*yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		for _, top := range doc.Content {
			for _, task := range runTasks(top) {
				nodes = append(nodes, task.node)
			}
		}
	}
	return nodes
}

func findTaskByPrefix(tasks []*yaml.Node, prefix string) *yaml.Node {
	for _, task := range tasks {
		if n := mappingValue(task, "name"); n != nil && strings.HasPrefix(n.Value, prefix) {
			return task
		}
	}
	return nil
}

// whenText is a when: as one string, whether it is one condition or a list of them.
func whenText(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	if n.Kind == yaml.SequenceNode {
		parts := make([]string, 0, len(n.Content))
		for _, c := range n.Content {
			parts = append(parts, c.Value)
		}
		return strings.Join(parts, "\n")
	}
	return n.Value
}
