package wsi

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestW36RulesParse(t *testing.T) {
	rules, err := parseRules([]byte(`[
		{"app": "^org\\.lightning_matrix\\.Lightning$", "send_keys": "ctrl+enter"},
		{"app": "Editor", "paste_keys": "Ctrl+Shift+V", "send_keys": "Enter Ctrl+S"},
		{"app": "kitty", "send_keys": "none"}
	]`))
	if err != nil || len(rules) != 3 {
		t.Fatalf("rules %v err %v", rules, err)
	}
	if len(rules[0].send) != 1 || rules[0].send[0].name != "Ctrl+Enter" ||
		!slices.Equal(rules[0].send[0].keys, []string{"29:1", "28:1", "28:0", "29:0"}) || rules[0].paste != nil {
		t.Fatalf("rule 1 %+v", rules[0])
	}
	if len(rules[1].send) != 2 || rules[1].send[1].name != "Ctrl+S" ||
		!slices.Equal(rules[1].paste[0].keys, []string{"29:1", "42:1", "47:1", "47:0", "42:0", "29:0"}) {
		t.Fatalf("rule 2 %+v", rules[1])
	}
	if !rules[2].sendSet || len(rules[2].send) != 0 {
		t.Fatalf("rule 3: none sends nothing: %+v", rules[2])
	}
	if rules, err := parseRules([]byte(`[]`)); err != nil || len(rules) != 0 {
		t.Fatalf("an empty list: %v %v", rules, err)
	}
}

// The rules file the speech-to-text play installs (files/home/.config/speech-to-text/
// paste-rules.json) sends Lightning's message with Ctrl+Enter, the key Lightning sends on
// with enterInsertsNewline, which the teamchat Lightning look sets; other apps keep Enter.
func TestW36TheDeployedRulesSendCtrlEnterToLightning(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "files", "home", ".config", "speech-to-text", "paste-rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	rules, err := parseRules(raw)
	if err != nil {
		t.Fatal(err)
	}
	_, got := matchRule(rules, "org.lightning_matrix.Lightning")
	if got == nil || len(got.send) != 1 || got.send[0].name != "Ctrl+Enter" || got.paste != nil {
		t.Fatalf("Lightning's rule %+v", got)
	}
	if _, other := matchRule(rules, "org.gnome.TextEditor"); other != nil {
		t.Fatalf("another app matched a rule: %+v", other)
	}
}

func TestW36RulesMatchFirstInOrder(t *testing.T) {
	rules, err := parseRules([]byte(`[{"app": "Light", "send_keys": "Ctrl+Enter"}, {"app": "Lightning", "send_keys": "none"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if n, r := matchRule(rules, "org.lightning_matrix.Lightning"); n != 1 || r != &rules[0] {
		t.Fatalf("the first match: %d %v", n, r)
	}
	if n, r := matchRule(rules, "org.gnome.TextEditor"); n != 0 || r != nil {
		t.Fatalf("no match: %d %v", n, r)
	}
	if n, r := matchRule(rules, ""); n != 0 || r != nil {
		t.Fatalf("no window class matches no rule: %d %v", n, r)
	}
}

// --paste-rule is the same rules answered for wsi-stream, which pastes in streaming mode: the
// rule a window class matches as JSON on stdout, and nothing recorded.
func TestW36PasteRuleAnswersForAWindowClass(t *testing.T) {
	k := newKit(t)
	dir := filepath.Join(k.home, ".config", "speech-to-text")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "paste-rules.json")
	if err := os.WriteFile(path, []byte(`[{"app": "Lightning", "send_keys": "Ctrl+Enter"},
		{"app": "TextEditor", "paste_keys": "Ctrl+Shift+V", "send_keys": "none"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ wm, want string }{
		{"org.lightning_matrix.Lightning", `{"rule":1,"paste":null,"send":[["29:1","28:1","28:0","29:0"]],"send_set":true,"paste_names":"","send_names":"Ctrl+Enter"}`},
		{"org.gnome.TextEditor", `{"rule":2,"paste":[["29:1","42:1","47:1","47:0","42:0","29:0"]],"send":[],"send_set":true,"paste_names":"Ctrl+Shift+V","send_names":"nothing"}`},
		{"kitty", `{"rule":0,"paste":null,"send":null,"send_set":false,"paste_names":"","send_names":""}`},
		{"", `{"rule":0,"paste":null,"send":null,"send_set":false,"paste_names":"","send_names":""}`},
	} {
		k.out.Reset()
		if code := k.exec("--paste-rule", c.wm); code != 0 || k.out.String() != c.want+"\n" {
			t.Fatalf("%q: exit %d out %q err %s", c.wm, code, k.out.String(), k.errb.String())
		}
	}
	if k.called("pw-record") {
		t.Fatal("--paste-rule recorded")
	}

	if err := os.WriteFile(path, []byte(`[{"app": "("}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	k.out.Reset()
	if code := k.exec("--paste-rule", ""); code != 1 || k.out.Len() != 0 {
		t.Fatalf("a bad rule: exit %d out %q", code, k.out.String())
	}
	k.wantStderr(`wsi: Cannot use the paste rules in ` + path + `: rule 1: app pattern "(" does not compile`)

	k = newKit(t)
	if code := k.exec("--paste-rule"); code != 2 {
		t.Fatalf("no value: exit %d", code)
	}
	k.wantStderr("--paste-rule requires a value")
}

// A fault names the rule and its cause; nothing is skipped.
func TestW36RulesFaultsAreNamed(t *testing.T) {
	for _, c := range []struct{ json, want string }{
		{`{"app": "x"}`, "not a JSON array of rules"},
		{`[{"app": "x", "send_keys": "Enter"}] [`, "not a JSON array of rules: more after the array"},
		{`[{"app": "x", "send": "Enter"}]`, `unknown field "send"`},
		{`[{"send_keys": "Enter"}]`, "rule 1: no app pattern"},
		{`[{"app": "x", "send_keys": "Enter"}, {"app": "(", "send_keys": "Enter"}]`, `rule 2: app pattern "(" does not compile: error parsing regexp`},
		{`[{"app": "x"}]`, "rule 1 sets neither paste_keys nor send_keys"},
		{`[{"app": "x", "paste_keys": "none"}]`, "rule 1 paste_keys: none is only for send_keys"},
		{`[{"app": "x", "send_keys": "Ctrl+Entr"}]`, `rule 1 send_keys: unknown key "Entr" in "Ctrl+Entr" (key names: Ctrl, Shift, Alt, Super, A-Z, 0-9, Enter, Tab, Space, Insert, Escape, Backspace, Delete)`},
		{`[{"app": "x", "send_keys": "Enter+Ctrl"}]`, `rule 1 send_keys: "Enter+Ctrl" has Ctrl after its key: modifiers come first, one other key last`},
		{`[{"app": "x", "send_keys": "Ctrl+Shift"}]`, `rule 1 send_keys: "Ctrl+Shift" has no key besides its modifiers`},
		{`[{"app": "x", "send_keys": "Ctrl+A+B"}]`, `rule 1 send_keys: "Ctrl+A+B" has more than one key besides its modifiers`},
		{`[{"app": "x", "send_keys": "Ctrl+Ctrl+A"}]`, `rule 1 send_keys: "Ctrl+Ctrl+A" names Ctrl twice`},
		{`[{"app": "x", "send_keys": "Ctrl++A"}]`, `rule 1 send_keys: "Ctrl++A" has an empty key name`},
		{`[{"app": "x", "paste_keys": "Ctrl+Vee"}]`, `rule 1 paste_keys: unknown key "Vee" in "Ctrl+Vee"`},
		{`null`, "not a JSON array of rules: null"},
		{`[{"app": "x", "send_keys": " "}]`, `rule 1 send_keys: no key combination in " " (none sends nothing)`},
		{`[{"app": "x", "paste_keys": "  "}]`, `rule 1 paste_keys: no key combination in "  "`},
	} {
		_, err := parseRules([]byte(c.json))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.json, err, c.want)
		}
	}
}
