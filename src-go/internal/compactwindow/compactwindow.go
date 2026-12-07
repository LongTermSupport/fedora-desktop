// Package compactwindow decides the auto-compact window a ccy or cc session starts with
// (lts-agentic-ccy issue 119). CLAUDE_CODE_AUTO_COMPACT_WINDOW beats Claude Code's
// autoCompactWindow setting, so a launcher that always exports it silently overrides a
// project's own window. Both launchers ask this package instead:
//
//   - W1. Neither an export nor a project setting: the ccy default, Default, is exported. It is
//     a deliberate cost ceiling for the 1M-context models, written in full digits because the
//     variable has no suffix handling (docs/ccy.md).
//   - W2. The project's Claude settings name autoCompactWindow: nothing is exported, so Claude
//     Code applies the project's value. The files are the project settings Claude Code reads,
//     .claude/settings.local.json over .claude/settings.json; a null value is no setting.
//   - W3. CLAUDE_CODE_AUTO_COMPACT_WINDOW already exported (the owner's shell): it wins over
//     both and is passed on unchanged.
//   - W4. A settings file that cannot be read, or is not a JSON object, stops the launch with an
//     error naming it: an unknown window is never guessed.
//   - W5. Describe is the one line a launch prints: the window in force and where it came from.
package compactwindow

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const (
	// Var is Claude Code's auto-compact window: the context size it compacts at.
	Var = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"
	// Default is the ccy window in tokens (claude-yolo, Plan 00133).
	Default = "600000"
	// Key is the Claude Code setting the variable beats.
	Key = "autoCompactWindow"
	// Local is the project's untracked settings, which Claude Code reads over Shared.
	Local = ".claude/settings.local.json"
	// Shared is the project's tracked settings.
	Shared = ".claude/settings.json"
)

// Source is where the window in force comes from.
type Source int

const (
	// FromDefault is W1.
	FromDefault Source = iota
	// FromProject is W2.
	FromProject
	// FromExport is W3.
	FromExport
)

// Window is the decision.
type Window struct {
	Value  string // the window in force, as written where it came from
	Source Source
	File   string // the settings file, for FromProject
}

// ReadFile reads a file by its path from the project's checkout: its content, and whether it is
// there.
type ReadFile func(rel string) (content []byte, present bool, err error)

// Decide is W1-W4.
func Decide(getenv func(string) string, read ReadFile) (Window, error) {
	if v := getenv(Var); v != "" {
		return Window{Value: v, Source: FromExport}, nil
	}
	for _, rel := range []string{Local, Shared} {
		value, found, err := setting(read, rel)
		if err != nil {
			return Window{}, err
		}
		if found {
			return Window{Value: value, Source: FromProject, File: rel}, nil
		}
	}
	return Window{Value: Default, Source: FromDefault}, nil
}

// setting is rel's autoCompactWindow, as text, and whether it names one.
func setting(read ReadFile, rel string) (string, bool, error) {
	content, present, err := read(rel)
	if err != nil {
		return "", false, fmt.Errorf("cannot read the project's Claude settings %s, so the auto-compact window cannot be known: %w", rel, err)
	}
	if !present {
		return "", false, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(content, &doc); err != nil || doc == nil {
		if err == nil {
			err = fmt.Errorf("it is null")
		}
		return "", false, fmt.Errorf("the project's Claude settings %s are not a JSON object (%w); fix the file, so the auto-compact window can be read from it", rel, err)
	}
	raw, ok := doc[Key]
	if !ok || bytes.Equal(raw, []byte("null")) {
		return "", false, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, true, nil
	}
	return string(raw), true, nil
}

// Export is the value the launcher puts in the session's environment, or "" for none (W2).
func (w Window) Export() string {
	if w.Source == FromProject {
		return ""
	}
	return w.Value
}

// Entry is the environment entry VAR=value.
func Entry(value string) string { return Var + "=" + value }

// Env is the entries the launcher adds to the session's environment: Entry of Export, or none.
func (w Window) Env() []string {
	if v := w.Export(); v != "" {
		return []string{Entry(v)}
	}
	return nil
}

// Describe is W5.
func (w Window) Describe() string {
	switch w.Source {
	case FromProject:
		return fmt.Sprintf("Auto-compact window: %s tokens, the project's %s in %s", w.Value, Key, w.File)
	case FromExport:
		return fmt.Sprintf("Auto-compact window: %s tokens, from %s exported where this was launched", w.Value, Var)
	case FromDefault:
	}
	return fmt.Sprintf("Auto-compact window: %s tokens, the ccy default (set %s in %s to change it)", w.Value, Key, Shared)
}
