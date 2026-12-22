package wsi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Paste rules (W36, issue #726): an ordered list in paste-rules.json, each an app pattern on
// the window class the panel names, with the keys to paste with and the keys to send after
// the paste, so an app with its own key combination needs a rule, not a feature. The first
// rule that matches decides; an app no rule matches keeps the default keys.

// rulesFile is where the rules are read from, under the XDG configuration directory.
const rulesFile = "speech-to-text/paste-rules.json"

// keyNames are the names a chord takes (linux/input-event-codes.h); modifiers come first.
var (
	modifierCodes = map[string]string{"ctrl": "29", "shift": "42", "alt": "56", "super": "125"}
	keyCodes      = map[string]string{
		"enter": "28", "tab": "15", "space": "57", "insert": "110", "escape": "1",
		"backspace": "14", "delete": "111",
		"1": "2", "2": "3", "3": "4", "4": "5", "5": "6", "6": "7", "7": "8", "8": "9", "9": "10", "0": "11",
		"q": "16", "w": "17", "e": "18", "r": "19", "t": "20", "y": "21", "u": "22", "i": "23", "o": "24", "p": "25",
		"a": "30", "s": "31", "d": "32", "f": "33", "g": "34", "h": "35", "j": "36", "k": "37", "l": "38",
		"z": "44", "x": "45", "c": "46", "v": "47", "b": "48", "n": "49", "m": "50",
	}
	modifierNames = map[string]string{"ctrl": "Ctrl", "shift": "Shift", "alt": "Alt", "super": "Super"}
)

const keyNameList = "Ctrl, Shift, Alt, Super, A-Z, 0-9, Enter, Tab, Space, Insert, Escape, Backspace, Delete"

// chord is one key combination as ydotool presses it, with the name the log gives it.
type chord struct {
	name string
	keys []string
}

// pasteRule is one parsed rule; paste nil keeps the default paste key, and sendSet false the
// default Enter and save (sendSet with no chords is "none").
type pasteRule struct {
	app     *regexp.Regexp
	paste   []chord
	send    []chord
	sendSet bool
}

type ruleJSON struct {
	App       string `json:"app"`
	PasteKeys string `json:"paste_keys"`
	SendKeys  string `json:"send_keys"`
}

// rulesPath is $XDG_CONFIG_HOME/speech-to-text/paste-rules.json, else under ~/.config.
func (r *run) rulesPath() string {
	if cfg := r.env.Getenv("XDG_CONFIG_HOME"); cfg != "" {
		return filepath.Join(cfg, rulesFile)
	}
	return filepath.Join(r.home, ".config", rulesFile)
}

// readRules is the rules file judged whole; a missing file is no rules.
func (r *run) readRules() ([]pasteRule, error) {
	path := r.rulesPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var rules []pasteRule
	if err == nil {
		rules, err = parseRules(data)
	}
	if err != nil {
		return nil, fmt.Errorf("the paste rules in %s: %w", path, err)
	}
	return rules, nil
}

// loadRules reads the rules for an auto-paste run, failing it on any fault.
func (r *run) loadRules(ctx context.Context) error {
	rules, err := r.readRules()
	if err != nil {
		return r.fail(ctx, "Cannot use "+err.Error())
	}
	r.rules = rules
	r.log.debug(fmt.Sprintf("Paste rules: %d from %s", len(rules), r.rulesPath()))
	return nil
}

// ruleAnswer is --paste-rule's one JSON line: the rule's number (0: none matched) and its
// ydotool key events per chord; paste null keeps the default paste key, send_set false the
// default Enter and save, and send [] with send_set is "none".
type ruleAnswer struct {
	Rule    int        `json:"rule"`
	Paste   [][]string `json:"paste"`
	Send    [][]string `json:"send"`
	SendSet bool       `json:"send_set"`
	// The chords' names for the log, as wsi logs them ("" where the default stays)
	PasteNames string `json:"paste_names"`
	SendNames  string `json:"send_names"`
}

// answerPasteRule is --paste-rule (W36): the rule the window class matches, for wsi-stream.
func (r *run) answerPasteRule() term.ExitCode {
	rules, err := r.readRules()
	if err != nil {
		if _, werr := fmt.Fprintf(r.env.Stderr, "wsi: Cannot use %v\n", err); werr != nil {
			return term.ExitFailure
		}
		return term.ExitFailure
	}
	n, rule := matchRule(rules, r.o.pasteRule)
	a := ruleAnswer{Rule: n}
	if rule != nil {
		a.Paste, a.Send, a.SendSet = chordKeys(rule.paste), chordKeys(rule.send), rule.sendSet
		if rule.paste != nil {
			a.PasteNames = chordNames(rule.paste)
		}
		if rule.sendSet {
			a.SendNames = chordNames(rule.send)
			if a.Send == nil {
				a.Send = [][]string{}
			}
		}
	}
	line, err := json.Marshal(a)
	if err != nil {
		return term.ExitFailure
	}
	if _, err := fmt.Fprintf(r.env.Stdout, "%s\n", line); err != nil {
		return term.ExitFailure
	}
	return term.ExitOK
}

func chordKeys(chords []chord) [][]string {
	if chords == nil {
		return nil
	}
	keys := make([][]string, len(chords))
	for i, c := range chords {
		keys[i] = c.keys
	}
	return keys
}

// parseRules is the whole file judged: any fault fails it, naming the rule and the cause.
func parseRules(data []byte) ([]pasteRule, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var raw []ruleJSON
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("not a JSON array of rules: %w", err)
	}
	if raw == nil {
		return nil, errors.New("not a JSON array of rules: null")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("not a JSON array of rules: more after the array")
	}
	rules := make([]pasteRule, 0, len(raw))
	for i, j := range raw {
		rule, err := parseRule(i+1, j)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func parseRule(n int, j ruleJSON) (pasteRule, error) {
	if j.App == "" {
		return pasteRule{}, fmt.Errorf("rule %d: no app pattern", n)
	}
	app, err := regexp.Compile(j.App)
	if err != nil {
		return pasteRule{}, fmt.Errorf("rule %d: app pattern %q does not compile: %w", n, j.App, err)
	}
	if j.PasteKeys == "" && j.SendKeys == "" {
		return pasteRule{}, fmt.Errorf("rule %d sets neither paste_keys nor send_keys", n)
	}
	rule := pasteRule{app: app}
	if j.PasteKeys != "" {
		if strings.EqualFold(j.PasteKeys, "none") {
			return pasteRule{}, fmt.Errorf("rule %d paste_keys: none is only for send_keys", n)
		}
		if rule.paste, err = parseKeys(j.PasteKeys); err != nil {
			return pasteRule{}, fmt.Errorf("rule %d paste_keys: %w", n, err)
		}
	}
	if j.SendKeys != "" {
		rule.sendSet = true
		if !strings.EqualFold(j.SendKeys, "none") {
			if rule.send, err = parseKeys(j.SendKeys); err != nil {
				return pasteRule{}, fmt.Errorf("rule %d send_keys: %w%s", n, err, noneHint(err))
			}
		}
	}
	return rule, nil
}

// errNoChord is a keys field that is set but names no key combination.
var errNoChord = errors.New("no key combination")

// noneHint points a send_keys that names no keys at "none", the way to send nothing.
func noneHint(err error) string {
	if errors.Is(err, errNoChord) {
		return " (none sends nothing)"
	}
	return ""
}

// parseKeys is chords separated by spaces; a field of only spaces is refused, never read as
// no keys.
func parseKeys(s string) ([]chord, error) {
	var chords []chord
	for _, text := range strings.Fields(s) {
		c, err := parseChord(text)
		if err != nil {
			return nil, err
		}
		chords = append(chords, c)
	}
	if len(chords) == 0 {
		return nil, fmt.Errorf("%w in %q", errNoChord, s)
	}
	return chords, nil
}

// parseChord is modifiers first and one other key last, joined by "+": the modifiers are
// pressed in order, the key pressed and released, then the modifiers released in reverse.
func parseChord(text string) (chord, error) {
	var mods, names []string
	key := ""
	for _, part := range strings.Split(text, "+") {
		name := strings.ToLower(part)
		if name == "" {
			return chord{}, fmt.Errorf("%q has an empty key name", text)
		}
		if code, ok := modifierCodes[name]; ok {
			if key != "" {
				return chord{}, fmt.Errorf("%q has %s after its key: modifiers come first, one other key last", text, modifierNames[name])
			}
			if slices.Contains(names, modifierNames[name]) {
				return chord{}, fmt.Errorf("%q names %s twice", text, modifierNames[name])
			}
			mods = append(mods, code)
			names = append(names, modifierNames[name])
			continue
		}
		code, ok := keyCodes[name]
		if !ok {
			return chord{}, fmt.Errorf("unknown key %q in %q (key names: %s)", part, text, keyNameList)
		}
		if key != "" {
			return chord{}, fmt.Errorf("%q has more than one key besides its modifiers", text)
		}
		key = code
		names = append(names, keyLabel(name))
	}
	if key == "" {
		return chord{}, fmt.Errorf("%q has no key besides its modifiers", text)
	}
	keys := make([]string, 0, 2*len(mods)+2)
	for _, m := range mods {
		keys = append(keys, m+":1")
	}
	keys = append(keys, key+":1", key+":0")
	for i := len(mods) - 1; i >= 0; i-- {
		keys = append(keys, mods[i]+":0")
	}
	return chord{name: strings.Join(names, "+"), keys: keys}, nil
}

// keyLabel is a key's name as the log shows it: a letter upper case, a word capitalised.
func keyLabel(name string) string {
	return strings.ToUpper(name[:1]) + name[1:]
}

// matchRule is the first rule whose pattern matches the window class, and its number; a
// paste with no window class matches none.
func matchRule(rules []pasteRule, wm string) (int, *pasteRule) {
	if wm == "" {
		return 0, nil
	}
	for i := range rules {
		if rules[i].app.MatchString(wm) {
			return i + 1, &rules[i]
		}
	}
	return 0, nil
}

// chordNames is the log's text for a list of chords.
func chordNames(chords []chord) string {
	if len(chords) == 0 {
		return "nothing"
	}
	names := make([]string, len(chords))
	for i, c := range chords {
		names[i] = c.name
	}
	return strings.Join(names, " ")
}
