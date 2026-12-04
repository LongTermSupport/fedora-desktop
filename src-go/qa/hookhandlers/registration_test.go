package hookhandlers

import (
	"strings"
	"testing"
	"testing/fstest"
)

const registeredConfig = `plugins:
  paths: []
  plugins:
    - path: ".claude/hooks/handlers/session_start/hooks_path.py"
      event_type: "session_start"
      handlers: ["HooksPathHandler"]
      enabled: true
`

// registeredTree is a tree whose one handler module is registered, beside a helper module, an
// example and a test, none of which the daemon loads as a handler.
func registeredTree() fstest.MapFS {
	return fstest.MapFS{
		configFile: {Data: []byte(registeredConfig)},
		".claude/hooks/handlers/session_start/hooks_path.py":             {Data: []byte("x")},
		".claude/hooks/handlers/pre_tool_use/_raw_command_judge.py":      {Data: []byte("x")},
		".claude/hooks/handlers/pre_tool_use/example_handler.py.example": {Data: []byte("x")},
		".claude/hooks/handlers/session_start/tests/test_hooks_path.py":  {Data: []byte("x")},
		".claude/hooks/handlers/README.md":                               {Data: []byte("x")},
	}
}

func TestEveryHandlerModuleIsRegistered(t *testing.T) {
	found, err := unregistered(registeredTree())
	if err != nil || len(found) != 0 {
		t.Fatalf("found %v, err %v", found, err)
	}
}

// K9 red: Plan 00284's plan_drift.py was committed with no plugin entry, so the daemon never
// loaded it, and its tests (which call it directly) passed.
func TestAHandlerModuleWithNoEntryIsAFinding(t *testing.T) {
	tree := registeredTree()
	tree[".claude/hooks/handlers/session_start/plan_drift.py"] = &fstest.MapFile{Data: []byte("x")}
	found, err := unregistered(tree)
	if err != nil || len(found) != 1 || !strings.Contains(found[0], "session_start/plan_drift.py has no entry") {
		t.Fatalf("found %v, err %v", found, err)
	}
}

func TestAnEntryUnderTheWrongEventOrForNoFileIsAFinding(t *testing.T) {
	tree := registeredTree()
	tree[configFile] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(registeredConfig, `event_type: "session_start"`, `event_type: "stop"`) +
		"    - path: \".claude/hooks/handlers/stop/gone.py\"\n      event_type: \"stop\"\n")}
	found, err := unregistered(tree)
	if err != nil || len(found) != 2 {
		t.Fatalf("found %v, err %v", found, err)
	}
	joined := strings.Join(found, "\n")
	for _, want := range []string{"registered as stop", "stop/gone.py is registered but is not a handler module"} {
		if !strings.Contains(joined, want) {
			t.Errorf("findings lack %q:\n%s", want, joined)
		}
	}
}

func TestAnUnreadableConfigCannotBeJudged(t *testing.T) {
	tree := registeredTree()
	delete(tree, configFile)
	if _, err := unregistered(tree); err == nil {
		t.Fatal("a missing config was judged")
	}
	tree[configFile] = &fstest.MapFile{Data: []byte("plugins: [unclosed\n")}
	if _, err := unregistered(tree); err == nil {
		t.Fatal("an unparseable config was judged")
	}
}
