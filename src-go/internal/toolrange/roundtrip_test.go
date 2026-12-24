package toolrange_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

// pinJSON is a pin as JSON, whose keys json.Marshal sorts.
func pinJSON(t *testing.T, root, tool string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, pinPath(tool)))
	if err != nil {
		t.Fatal(err)
	}
	var pin map[string]any
	if err := yaml.Unmarshal(data, &pin); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The lock this package writes from the two real pins, read by the plays' reader, gives the plays
// what the pins give them.
func TestThePlaysReadTheLockAsThePins(t *testing.T) {
	root := t.TempDir()
	copyPins(t, root)
	pins, err := toolrange.ReadPins(root)
	if err != nil {
		t.Fatal(err)
	}
	l := toolrange.Lock{}
	for tool, e := range pins {
		l[tool] = toolrange.State{Confirmed: &e}
	}
	path := filepath.Join(root, "lock.json")
	if err := writeLock(l, path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "vars"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "vars/tool-ranges.yml"), []byte(`{"tool_ranges_enabled": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	const reader = `
import json, sys
from pathlib import Path
sys.path.insert(0, sys.argv[1])
from helpers.tool_release import release
root = Path(sys.argv[2])
pins = {t: root / f"files/usr/local/share/{t}/{t}-release.pin" for t in release.TOOLS}
print(json.dumps({t: release.for_pin(p, root, {}, json.loads, root / "lock.json") for t, p in pins.items()}))
`
	res, err := execx.OS{}.Run(t.Context(), execx.Cmd{Name: "python3", Args: []string{"-c", reader, "../../..", root}})
	if err != nil {
		t.Fatalf("%v: %s", err, res.Stderr)
	}
	var got map[string]map[string]any
	if err := json.Unmarshal(res.Stdout, &got); err != nil {
		t.Fatalf("%v: %s", err, res.Stdout)
	}
	for tool, e := range pins {
		var want map[string]any
		if err := json.Unmarshal(pinJSON(t, root, tool), &want); err != nil {
			t.Fatal(err)
		}
		if tool == "teamchat" {
			want["teamchat_source_commit"] = "" // its pin names none
		}
		have, err := json.Marshal(got[tool])
		if err != nil {
			t.Fatal(err)
		}
		expect, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if string(have) != string(expect) {
			t.Errorf("%s %s:\n%s\nwant\n%s", tool, e.Version, have, expect)
		}
	}
}
