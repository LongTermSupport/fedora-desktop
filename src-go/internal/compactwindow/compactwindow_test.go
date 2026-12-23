package compactwindow

import (
	"errors"
	"strings"
	"testing"
)

// files is a project's settings files by their path from the checkout.
type files map[string]string

func (f files) read(rel string) ([]byte, bool, error) {
	text, ok := f[rel]
	if !ok {
		return nil, false, nil
	}
	return []byte(text), true, nil
}

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func decide(t *testing.T, vars map[string]string, f files) Window {
	t.Helper()
	w, err := Decide(env(vars), f.read)
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	return w
}

// W1: no export and no project setting is the ccy default, exported.
func TestNoSettingIsTheDefault(t *testing.T) {
	for _, f := range []files{{}, {Shared: `{"model":"opus"}`}, {Local: `{}`, Shared: `{"autoCompactWindow":null}`}} {
		w := decide(t, nil, f)
		if w.Source != FromDefault || w.Value != Default || w.Export() != Default {
			t.Errorf("%v: got %+v, export %q", f, w, w.Export())
		}
	}
	if Default != "600000" {
		t.Errorf("the default is %s", Default)
	}
}

// W2: a project setting wins over the default, and the launcher exports nothing, so Claude Code
// applies the setting itself.
func TestAProjectSettingIsNotOverridden(t *testing.T) {
	w := decide(t, nil, files{Shared: `{"autoCompactWindow": 480000}`})
	if w.Source != FromProject || w.Value != "480000" || w.File != Shared || w.Export() != "" {
		t.Errorf("got %+v, export %q", w, w.Export())
	}
	w = decide(t, nil, files{Shared: `{"autoCompactWindow": 480000}`, Local: `{"autoCompactWindow": "300000"}`})
	if w.Source != FromProject || w.Value != "300000" || w.File != Local || w.Export() != "" {
		t.Errorf("the local file is Claude Code's higher one: got %+v", w)
	}
}

// W3: an export wins over both, and is passed on as it is.
func TestAnExportWins(t *testing.T) {
	w := decide(t, map[string]string{Var: "500000"}, files{Shared: `{"autoCompactWindow": 480000}`})
	if w.Source != FromExport || w.Value != "500000" || w.Export() != "500000" {
		t.Errorf("got %+v, export %q", w, w.Export())
	}
}

// W4: a settings file that is not a JSON object, or cannot be read, stops the launch, naming it.
func TestABrokenSettingsFileFails(t *testing.T) {
	for _, text := range []string{`{"autoCompactWindow": `, `[1]`, ``} {
		_, err := Decide(env(nil), files{Shared: text}.read)
		if err == nil || !strings.Contains(err.Error(), Shared) {
			t.Errorf("%q: err %v", text, err)
		}
	}
	_, err := Decide(env(nil), func(string) ([]byte, bool, error) { return nil, false, errors.New("a link") })
	if err == nil || !strings.Contains(err.Error(), "a link") {
		t.Errorf("err %v", err)
	}
}

// Entry is the environment entry of a value, and nothing for no value.
func TestEntry(t *testing.T) {
	if got := Entry("480000"); got != "CLAUDE_CODE_AUTO_COMPACT_WINDOW=480000" {
		t.Errorf("Entry %q", got)
	}
	if got := (Window{Value: "480000", Source: FromProject}).Env(); got != nil {
		t.Errorf("a project's window exports %v", got)
	}
	if got := (Window{Value: Default, Source: FromDefault}).Env(); len(got) != 1 || got[0] != Entry(Default) {
		t.Errorf("the default exports %v", got)
	}
}

// W5: the line a launch prints says the window and where it came from.
func TestDescribeNamesTheSource(t *testing.T) {
	for _, c := range []struct {
		w    Window
		want []string
	}{
		{Window{Value: "600000", Source: FromDefault}, []string{"600000", "default", Shared}},
		{Window{Value: "480000", Source: FromProject, File: Shared}, []string{"480000", "autoCompactWindow", Shared}},
		{Window{Value: "500000", Source: FromExport}, []string{"500000", Var, "exported"}},
	} {
		line := c.w.Describe()
		for _, want := range c.want {
			if !strings.Contains(line, want) {
				t.Errorf("%q lacks %q", line, want)
			}
		}
		if !strings.HasPrefix(line, "Auto-compact window: ") || strings.Contains(line, "\n") {
			t.Errorf("%q", line)
		}
	}
}
