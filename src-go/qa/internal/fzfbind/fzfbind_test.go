package fzfbind

import (
	"slices"
	"testing"
)

func TestRead(t *testing.T) {
	cases := []struct {
		spec     string
		bindings []Binding
		open     string
	}{
		{"q:abort", []Binding{{Trigger: "q", Actions: []string{"abort"}}}, ""},
		{"tab:toggle+down", []Binding{{Trigger: "tab", Actions: []string{"toggle", "down"}}}, ""},
		{"ctrl-j:down,ctrl-k:up", []Binding{{Trigger: "ctrl-j", Actions: []string{"down"}}, {Trigger: "ctrl-k", Actions: []string{"up"}}}, ""},
		{
			"ctrl-x:execute(rm {}),ctrl-a:accept",
			[]Binding{{Trigger: "ctrl-x", Actions: []string{"execute"}}, {Trigger: "ctrl-a", Actions: []string{"accept"}}},
			"",
		},
		{"focus:transform-header^case {n} in ", []Binding{{Trigger: "focus", Actions: []string{"transform-header"}}}, "^"},
		{"ctrl-o:execute:vim {}", []Binding{{Trigger: "ctrl-o", Actions: []string{"execute"}}}, ""},
		{",:accept", []Binding{{Trigger: ",", Actions: []string{"accept"}}}, ""},
		{"bspace:backward-delete-char/eof", []Binding{{Trigger: "bspace", Actions: []string{"backward-delete-char/eof"}}}, ""},
		{"%s:accept", []Binding{{Trigger: "%s", Actions: []string{"accept"}}}, ""},
		{"start:transform-query:printf %s \"$Q\"", []Binding{{Trigger: "start", Actions: []string{"transform-query"}}}, ""},
		{"ctrl-x:execute(rm)+accept", []Binding{{Trigger: "ctrl-x", Actions: []string{"execute", "accept"}}}, ""},
	}
	for _, c := range cases {
		got, open, err := Read(c.spec)
		if err != nil || open != c.open || len(got) != len(c.bindings) {
			t.Errorf("Read(%q) = %+v open=%q err=%v, want %+v open=%q", c.spec, got, open, err, c.bindings, c.open)
			continue
		}
		for i := range got {
			if got[i].Trigger != c.bindings[i].Trigger || !slices.Equal(got[i].Actions, c.bindings[i].Actions) {
				t.Errorf("Read(%q)[%d] = %+v, want %+v", c.spec, i, got[i], c.bindings[i])
			}
		}
	}
}

func TestReadRefusesWhatItCannotSee(t *testing.T) {
	for _, bad := range []string{"", "ctrl-a", "ctrl-a:", ":accept", "ctrl-a:Accept", "ctrl-a:accept,"} {
		if got, _, err := Read(bad); err == nil {
			t.Errorf("Read(%q) = %+v, want an error", bad, got)
		}
	}
}

func TestHiddenAction(t *testing.T) {
	cases := []struct {
		b    Binding
		want string
	}{
		{Binding{Trigger: "q", Actions: []string{"abort"}}, ""},
		{Binding{Trigger: "tab", Actions: []string{"toggle", "down"}}, ""},
		{Binding{Trigger: "ctrl-r", Actions: []string{"toggle-sort"}}, ""},
		{Binding{Trigger: "enter", Actions: []string{"accept"}}, ""},
		{Binding{Trigger: "double-click", Actions: []string{"accept"}}, ""},
		{Binding{Trigger: "start", Actions: []string{"last"}}, ""},
		{Binding{Trigger: "focus", Actions: []string{"transform-header"}}, ""},
		{Binding{Trigger: "change", Actions: []string{"reload"}}, ""},
		// Without --expect fzf cannot say which key accepted: any key accepting the highlighted
		// row is Enter.
		{Binding{Trigger: "ctrl-a", Actions: []string{"accept"}}, ""},
		{Binding{Trigger: "tab", Actions: []string{"toggle", "accept"}}, ""},
		{Binding{Trigger: "ctrl-j", Actions: []string{"accept-non-empty"}}, ""},
		// Display only: how the same rows are shown.
		{Binding{Trigger: "ctrl-w", Actions: []string{"change-preview-window"}}, ""},
		{Binding{Trigger: "ctrl-t", Actions: []string{"toggle-track"}}, ""},
		{Binding{Trigger: "ctrl-v", Actions: []string{"preview"}}, ""},
		{Binding{Trigger: "alt-p", Actions: []string{"change-preview", "change-prompt", "change-header", "change-border-label"}}, ""},
		{Binding{Trigger: "alt-t", Actions: []string{"track", "untrack", "toggle-search"}}, ""},
		{Binding{Trigger: "ctrl-o", Actions: []string{"accept", "become"}}, "become"},
		// A query edit or a select-all before accepting is read back by the caller
		// (--print-query, --multi): the key carries an action out (Fable's re-check, F1).
		{Binding{Trigger: "ctrl-s", Actions: []string{"put", "accept"}}, "put+accept"},
		{Binding{Trigger: "enter", Actions: []string{"clear-query", "accept"}}, "clear-query+accept"},
		{Binding{Trigger: "ctrl-a", Actions: []string{"select-all", "accept"}}, "select-all+accept"},
		{Binding{Trigger: "ctrl-t", Actions: []string{"toggle-all", "down", "accept-non-empty"}}, "toggle-all+accept-non-empty"},
		{Binding{Trigger: "ctrl-y", Actions: []string{"accept", "yank"}}, ""},
		{Binding{Trigger: "ctrl-d", Actions: []string{"put"}}, ""},
		{Binding{Trigger: "tab", Actions: []string{"toggle", "accept"}}, ""},
		{Binding{Trigger: "ctrl-x", Actions: []string{"execute"}}, "execute"},
		{Binding{Trigger: "ctrl-h", Actions: []string{"transform-header"}}, "transform-header"},
		{Binding{Trigger: "ctrl-z", Actions: []string{"some-future-action"}}, "some-future-action"},
	}
	for _, c := range cases {
		if got := HiddenAction(c.b); got != c.want {
			t.Errorf("HiddenAction(%+v) = %q, want %q", c.b, got, c.want)
		}
	}
}

// TestReadArgs: each action's argument is kept beside its name ("" for none), so a rule can
// judge what a transform or reload runs (Plan 00288).
func TestReadArgs(t *testing.T) {
	cases := []struct {
		spec string
		args [][]string
	}{
		{"down:transform(_bash-history-pick down)", [][]string{{"_bash-history-pick down"}}},
		{"tab:toggle+down", [][]string{{"", ""}}},
		{"ctrl-x:execute(rm {})+accept,q:abort", [][]string{{"rm {}", ""}, {""}}},
		{"ctrl-o:execute:vim {}", [][]string{{"vim {}"}}},
		{"up:reload[_bash-history-pick up]", [][]string{{"_bash-history-pick up"}}},
	}
	for _, c := range cases {
		got, _, err := Read(c.spec)
		if err != nil || len(got) != len(c.args) {
			t.Errorf("Read(%q) = %+v err=%v, want %d bindings", c.spec, got, err, len(c.args))
			continue
		}
		for i := range got {
			if !slices.Equal(got[i].Args, c.args[i]) {
				t.Errorf("Read(%q)[%d].Args = %q, want %q", c.spec, i, got[i].Args, c.args[i])
			}
		}
	}
}

// TestHiddenActionAllowedHelper: on a key, transform and reload are visible only when their
// argument is exactly one call of an allowlisted helper with plain words (Plan 00288, option A).
func TestHiddenActionAllowedHelper(t *testing.T) {
	key := func(actions []string, args []string) Binding {
		return Binding{Trigger: "down", Actions: actions, Args: args}
	}
	cases := []struct {
		name string
		b    Binding
		want string
	}{
		{"(a) helper transform", key([]string{"transform"}, []string{"_bash-history-pick down"}), ""},
		{"(a) helper with a $VAR word", key([]string{"transform"}, []string{`_bash-history-pick down "$FZF_QUERY"`}), ""},
		{"(b) inline shell", key([]string{"transform"}, []string{"echo down"}), "transform"},
		{"(c) unlisted helper", key([]string{"transform"}, []string{"_other-helper down"}), "transform"},
		{"(d) semicolon", key([]string{"transform"}, []string{"_bash-history-pick down; rm x"}), "transform"},
		{"(d) pipe", key([]string{"transform"}, []string{"_bash-history-pick down | sh"}), "transform"},
		{"(d) and-list", key([]string{"transform"}, []string{"_bash-history-pick down && rm x"}), "transform"},
		{"(d) command substitution", key([]string{"transform"}, []string{"_bash-history-pick $(id)"}), "transform"},
		{"(d) backquote", key([]string{"transform"}, []string{"_bash-history-pick `id`"}), "transform"},
		{"(d) unquoted var", key([]string{"transform"}, []string{"_bash-history-pick $FZF_QUERY"}), "transform"},
		{"(d) redirect", key([]string{"transform"}, []string{"_bash-history-pick down >x"}), "transform"},
		{"(e) helper reload", key([]string{"reload"}, []string{"_bash-history-pick up"}), ""},
		{"(e) other reload", key([]string{"reload"}, []string{"cat file"}), "reload"},
		{"execute stays hidden", key([]string{"execute"}, []string{"_bash-history-pick down"}), "execute"},
		{"become stays hidden", key([]string{"become"}, []string{"_bash-history-pick down"}), "become"},
		{"transform-query stays hidden", key([]string{"transform-query"}, []string{"_bash-history-pick down"}), "transform-query"},
		{"chained after a hidden action", key([]string{"execute", "transform"}, []string{"rm x", "_bash-history-pick down"}), "execute"},
		{"no argument recorded", key([]string{"transform"}, nil), "transform"},
		{"(f) event unchanged", Binding{Trigger: "focus", Actions: []string{"transform"}, Args: []string{"echo x"}}, ""},
	}
	for _, c := range cases {
		if got := HiddenAction(c.b); got != c.want {
			t.Errorf("%s: HiddenAction(%+v) = %q, want %q", c.name, c.b, got, c.want)
		}
	}
}

// TestHiddenActionReadsAllowedHelper: the allowance holds through Read, the path both the
// shell gate and the Go analyzer take (g).
func TestHiddenActionReadsAllowedHelper(t *testing.T) {
	got, open, err := Read("down:transform(_bash-history-pick down),up:transform(echo up)")
	if err != nil || open != "" || len(got) != 2 {
		t.Fatalf("Read = %+v open=%q err=%v", got, open, err)
	}
	if h := HiddenAction(got[0]); h != "" {
		t.Errorf("helper transform read from a spec = %q, want visible", h)
	}
	if h := HiddenAction(got[1]); h != "transform" {
		t.Errorf("inline transform read from a spec = %q, want transform", h)
	}
}

func TestClosesThenBinds(t *testing.T) {
	if !ClosesThenBinds("^", "x^,ctrl-a:accept") {
		t.Error("a closing caret followed by a comma is a second binding")
	}
	if !ClosesThenBinds("(", "x)+accept") {
		t.Error("a closing paren followed by + is a further action")
	}
	if ClosesThenBinds("^", ";; esac^") {
		t.Error("a closing caret at the end adds nothing")
	}
	if ClosesThenBinds("^", "no closer here") {
		t.Error("no closer adds nothing")
	}
	if ClosesThenBinds("", "x^,y") {
		t.Error("no open argument adds nothing")
	}
}
