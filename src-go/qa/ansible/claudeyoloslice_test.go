package ansible

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// claudeYoloPlay is the ccy install play, whose --check run issue 693 found failing.
var claudeYoloPlay = filepath.Join("..", "..", "..", "playbooks", "imports", "play-claude-yolo.yml")

// The play's "Work Out The Agents Slice Memory Caps" task is a read-only command whose result
// the next task parses with from_json. Ansible skips a command in check mode, so the result has
// no stdout and the parse fails: the play had no working --check. The task must run in check
// mode too (check_mode: false), and so must every other read-only command of the play a later
// task reads; the read-skipped-in-check-mode rule holds that class.
func TestTheAgentsSliceMemoryReadRunsInCheckMode(t *testing.T) {
	data, err := os.ReadFile(claudeYoloPlay)
	if err != nil {
		t.Fatal(err)
	}
	const name = "Work Out The Agents Slice Memory Caps"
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
				if n := mappingValue(task.node, "name"); n == nil || n.Value != name {
					continue
				}
				value, plain := boolOf(mappingValue(task.node, "check_mode"))
				if !plain || value {
					t.Fatalf("task %q has no check_mode: false, so ansible-playbook --check skips it "+
						"and the next task's from_json fails on its empty stdout", name)
				}
				return
			}
		}
	}
	t.Fatalf("no task named %q in %s: the test lost the task it guards", name, claudeYoloPlay)
}
