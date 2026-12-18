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
		{"down:transform(" + helper + " down)", [][]string{{helper + " down"}}},
		{"tab:toggle+down", [][]string{{"", ""}}},
		{"ctrl-x:execute(rm {})+accept,q:abort", [][]string{{"rm {}", ""}, {""}}},
		{"ctrl-o:execute:vim {}", [][]string{{"vim {}"}}},
		{"up:transform[" + helper + " up]", [][]string{{helper + " up"}}},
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

// helper is the one command a key may transform with: the play's root-owned install, named by
// its full path so PATH cannot put another program in its place.
const helper = "/usr/local/bin/_bash-history-pick"

// TestHiddenActionAllowedHelper: on a key, a transform is visible only when its argument is
// exactly one call of the allowed helper with plain words (Plan 00288, the owner's option A).
func TestHiddenActionAllowedHelper(t *testing.T) {
	key := func(actions []string, args []string) Binding {
		return Binding{Trigger: "down", Actions: actions, Args: args}
	}
	tr := []string{"transform"}
	cases := []struct {
		name string
		b    Binding
		want string
	}{
		{"(a) helper transform", key(tr, []string{helper + " down"}), ""},
		{"(b) inline shell", key(tr, []string{"echo down"}), "transform"},
		{"(c) unlisted helper", key(tr, []string{"/usr/local/bin/_other-helper down"}), "transform"},
		{"(c) the helper by bare name, found through PATH", key(tr, []string{"_bash-history-pick down"}), "transform"},
		{"(d) semicolon", key(tr, []string{helper + " down; rm x"}), "transform"},
		{"(d) pipe", key(tr, []string{helper + " down | sh"}), "transform"},
		{"(d) and-list", key(tr, []string{helper + " down && rm x"}), "transform"},
		{"(d) command substitution", key(tr, []string{helper + " $(id)"}), "transform"},
		{"(d) backquote", key(tr, []string{helper + " `id`"}), "transform"},
		{"(d) a variable", key(tr, []string{helper + " $FZF_QUERY"}), "transform"},
		{"(d) a quoted variable", key(tr, []string{helper + ` "$FZF_QUERY"`}), "transform"},
		{"(d) redirect", key(tr, []string{helper + " down >x"}), "transform"},
		{"(e) reload stays hidden, even of the helper", key([]string{"reload"}, []string{helper + " up"}), "reload"},
		{"execute stays hidden", key([]string{"execute"}, []string{helper + " down"}), "execute"},
		{"become stays hidden", key([]string{"become"}, []string{helper + " down"}), "become"},
		{"transform-query stays hidden", key([]string{"transform-query"}, []string{helper + " down"}), "transform-query"},
		{"chained after a hidden action", key([]string{"execute", "transform"}, []string{"rm x", helper + " down"}), "execute"},
		{"no argument recorded", key(tr, nil), "transform"},
		{"(f) event unchanged", Binding{Trigger: "focus", Actions: tr, Args: []string{"echo x"}}, ""},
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
	cases := []struct {
		spec string
		want []string
	}{
		{"down:transform(" + helper + " down),up:transform(echo up)", []string{"", "transform"}},
		// The "action:argument" form takes the rest of the specification as its argument, so a
		// binding after it is part of the helper's argument and the key is hidden (fd.7, F2).
		{"down:transform:" + helper + " down,ctrl-x:execute(rm x)", []string{"transform"}},
		{"down:transform:" + helper + " down", []string{""}},
	}
	for _, c := range cases {
		got, open, err := Read(c.spec)
		if err != nil || open != "" || len(got) != len(c.want) {
			t.Errorf("Read(%q) = %+v open=%q err=%v, want %d bindings", c.spec, got, open, err, len(c.want))
			continue
		}
		for i, b := range got {
			if h := HiddenAction(b); h != c.want[i] {
				t.Errorf("Read(%q)[%d]: HiddenAction = %q, want %q", c.spec, i, h, c.want[i])
			}
		}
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
