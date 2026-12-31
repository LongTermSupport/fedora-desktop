package historypick

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	toMatch = "change-pointer(" + PointerMatch + ")+change-prompt(" + PromptMatch + ")"
	toTyped = "change-pointer(" + PointerNone + ")+change-prompt(" + PromptTyped + ")"
)

// TestPointerIsBlankOnTheQueryRowAndMarksAMatch pins the other half of Plan 00288 Task 2.1: the
// pointer is the one sign of a selection, so it is blank on the typed row and a bar on a match.
func TestPointerIsBlankOnTheQueryRowAndMarksAMatch(t *testing.T) {
	if strings.TrimSpace(PointerNone) != "" || len([]rune(PointerNone)) != 1 {
		t.Errorf("PointerNone %q must be one blank", PointerNone)
	}
	if PointerMatch != "▌" {
		t.Errorf("PointerMatch %q must be the bar", PointerMatch)
	}
	down, err := Next("down", State{Query: "git st", Pos: 1, Matches: 3})
	if err != nil || !strings.HasPrefix(down.Actions, "change-pointer("+PointerMatch+")") {
		t.Errorf("down from the query row = %+v, %v: must put the pointer on match 1", down, err)
	}
	up, err := Next("up", State{Query: "git st", Pos: 1, Matches: 3, Moved: true})
	if err != nil || !strings.HasPrefix(up.Actions, "change-pointer("+PointerNone+")") {
		t.Errorf("up from match 1 = %+v, %v: must blank the pointer", up, err)
	}
}

// TestNext pins Plan 00288 Task 2.1: the typed query is the starting row; one Down takes the
// first match, also when it is the only one; Up from the first match returns to the query.
func TestNext(t *testing.T) {
	cases := []struct {
		name  string
		verb  string
		state State
		want  Step
	}{
		{
			name:  "(1)(2) down from the query row takes match 1 without moving",
			verb:  "down",
			state: State{Query: "git st", Pos: 1, Matches: 3},
			want:  Step{Actions: toMatch, Moved: true},
		},
		{
			name:  "(2) down with exactly one match",
			verb:  "down",
			state: State{Query: "git st", Pos: 1, Matches: 1},
			want:  Step{Actions: toMatch, Moved: true},
		},
		{
			name:  "down on a match moves down",
			verb:  "down",
			state: State{Query: "git st", Pos: 1, Matches: 3, Moved: true},
			want:  Step{Actions: "down", Moved: true},
		},
		{
			name:  "(5) down past the last match is fzf's own down",
			verb:  "down",
			state: State{Query: "git st", Pos: 3, Matches: 3, Moved: true},
			want:  Step{Actions: "down", Moved: true},
		},
		{
			name:  "(4) empty query: no query row, down moves",
			verb:  "down",
			state: State{Pos: 1, Matches: 3},
			want:  Step{Actions: "down"},
		},
		{
			name:  "no matches: down does nothing",
			verb:  "down",
			state: State{Query: "zz"},
			want:  Step{},
		},
		{
			name:  "(3) up from match 1 returns to the query row",
			verb:  "up",
			state: State{Query: "git st", Pos: 1, Matches: 3, Moved: true},
			want:  Step{Actions: toTyped},
		},
		{
			name:  "up below match 1 moves up",
			verb:  "up",
			state: State{Query: "git st", Pos: 2, Matches: 3, Moved: true},
			want:  Step{Actions: "up", Moved: true},
		},
		{
			name:  "up on the query row stays there",
			verb:  "up",
			state: State{Query: "git st", Pos: 1, Matches: 3},
			want:  Step{},
		},
		{
			name:  "(4) empty query: up moves",
			verb:  "up",
			state: State{Pos: 2, Matches: 3},
			want:  Step{Actions: "up"},
		},
	}
	for _, c := range cases {
		got, err := Next(c.verb, c.state)
		if err != nil || got != c.want {
			t.Errorf("%s: Next(%q, %+v) = %+v, %v; want %+v", c.name, c.verb, c.state, got, err, c.want)
		}
	}
}

// TestEveryOutputIsAMoveOrAPrompt is the owner's condition for the exception (Plan 00288, option
// A): over every state, each verb prints only a move (up, down), a prompt change, or nothing.
func TestEveryOutputIsAMoveOrAPrompt(t *testing.T) {
	allowed := map[string]bool{"": true, "up": true, "down": true, toMatch: true, toTyped: true}
	for _, verb := range []string{"down", "up"} {
		for _, s := range everyState() {
			got, err := Next(verb, s)
			if err != nil || !allowed[got.Actions] {
				t.Errorf("Next(%q, %+v) = %q, %v: not a move or a prompt", verb, s, got.Actions, err)
			}
		}
	}
}

// everyState is each query kind, match count up to three, cursor position and marker.
func everyState() []State {
	var out []State
	for _, query := range []string{"", "git st"} {
		for matches := range 4 {
			for pos := range matches + 1 {
				out = append(out,
					State{Query: query, Pos: pos, Matches: matches},
					State{Query: query, Pos: pos, Matches: matches, Moved: true})
			}
		}
	}
	return out
}

func TestNextRefusesAnUnknownVerb(t *testing.T) {
	if _, err := Next("sideways", State{}); !errors.Is(err, ErrUsage) {
		t.Errorf("Next(sideways) err = %v, want ErrUsage", err)
	}
}

// TestPromptsNameWhatEnterTakes pins (7).
func TestPromptsNameWhatEnterTakes(t *testing.T) {
	if !strings.Contains(PromptTyped, "as typed") || !strings.Contains(PromptMatch, "this match") {
		t.Errorf("prompts %q and %q must name what Enter takes", PromptTyped, PromptMatch)
	}
}

type fakeMarker struct {
	set      bool
	readErr  error
	writeErr error
	calls    []string
}

// brokenWriter is an output that refuses every write, as a closed pipe does.
type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func (f *fakeMarker) Exists(path string) (bool, error) {
	f.calls = append(f.calls, "exists "+path)
	return f.set, f.readErr
}

func (f *fakeMarker) Set(path string) error {
	f.calls = append(f.calls, "set "+path)
	f.set = true
	return f.writeErr
}

func (f *fakeMarker) Clear(path string) error {
	f.calls = append(f.calls, "clear "+path)
	f.set = false
	return f.writeErr
}

// TestRunAnswersHelp: --help and -h print the usage on stdout and succeed, reading nothing else.
func TestRunAnswersHelp(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		var out, errOut bytes.Buffer
		app := App{Getenv: env(nil), Marker: &fakeMarker{}, Stdout: &out, Stderr: &errOut}
		if code := app.Run([]string{arg}); code != term.ExitOK || !strings.Contains(out.String(), "_bash-history-pick down|up") || errOut.Len() != 0 {
			t.Errorf("Run %s = %v out=%q stderr=%q", arg, code, out.String(), errOut.String())
		}
	}
}

// TestFileMarker: the marker is a file the picker's private directory holds; clearing one that is
// not there is not an error, and setting one twice leaves it set.
func TestFileMarker(t *testing.T) {
	path := t.TempDir() + "/m"
	var m FileMarker
	steps := []struct {
		do   func() error
		want bool
	}{
		{func() error { return nil }, false},
		{func() error { return m.Clear(path) }, false},
		{func() error { return m.Set(path) }, true},
		{func() error { return m.Set(path) }, true},
		{func() error { return m.Clear(path) }, false},
	}
	for i, s := range steps {
		if err := s.do(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		got, err := m.Exists(path)
		if err != nil || got != s.want {
			t.Fatalf("step %d: Exists = %v, %v; want %v", i, got, err, s.want)
		}
	}
	// A path through a file cannot be read: an error, never "not there".
	if err := m.Set(path); err != nil {
		t.Fatal(err)
	}
	for name, op := range map[string]func(string) error{
		"Exists": func(p string) error { _, err := m.Exists(p); return err },
		"Set":    m.Set,
		"Clear":  m.Clear,
	} {
		if err := op(path + "/x"); err == nil {
			t.Errorf("%s through a file gave no error", name)
		}
	}
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// fzfEnv is fzf's environment for a bound command, with the picker's marker path, which the
// picker exports so the key's binding stays fixed text (fd.7 review, F1).
func fzfEnv(query, count string) map[string]string {
	return map[string]string{
		"FZF_QUERY": query, "FZF_POS": "1", "FZF_MATCH_COUNT": count,
		MarkerEnv: "/private/m",
	}
}

func TestRunPrintsTheActionsAndKeepsTheMarker(t *testing.T) {
	marker := &fakeMarker{}
	var out, errOut bytes.Buffer
	app := App{Getenv: env(fzfEnv("git st", "1")), Marker: marker, Stdout: &out, Stderr: &errOut}
	if code := app.Run([]string{"down"}); code != term.ExitOK || out.String() != toMatch || !marker.set {
		t.Errorf("Run down = %v out=%q marker=%v stderr=%q", code, out.String(), marker.set, errOut.String())
	}
	out.Reset()
	if code := app.Run([]string{"up"}); code != term.ExitOK || out.String() != toTyped || marker.set {
		t.Errorf("Run up = %v out=%q marker=%v", code, out.String(), marker.set)
	}
	if want := []string{"exists /private/m", "set /private/m", "exists /private/m", "clear /private/m"}; strings.Join(marker.calls, ";") != strings.Join(want, ";") {
		t.Errorf("marker calls = %q, want %q", marker.calls, want)
	}
}

// TestRunFailsWhenItCannotWrite: an output that refuses the actions, the usage, or the reason
// for a refusal, and a marker that cannot be written, each end the run as a failure, never as
// success with nothing printed.
func TestRunFailsWhenItCannotWrite(t *testing.T) {
	good := fzfEnv("git st", "2")
	cases := []struct {
		name   string
		args   []string
		marker *fakeMarker
		stdout io.Writer
		stderr io.Writer
		reason bool
	}{
		{"the actions cannot be printed", []string{"down"}, &fakeMarker{}, brokenWriter{}, &bytes.Buffer{}, true},
		{"the usage cannot be printed", []string{"--help"}, &fakeMarker{}, brokenWriter{}, &bytes.Buffer{}, true},
		{"the marker cannot be set", []string{"down"}, &fakeMarker{writeErr: errors.New("read-only")}, &bytes.Buffer{}, &bytes.Buffer{}, true},
		{"the marker cannot be cleared", []string{"up"}, &fakeMarker{set: true, writeErr: errors.New("read-only")}, &bytes.Buffer{}, &bytes.Buffer{}, true},
		{"the reason for a usage refusal cannot be printed", nil, &fakeMarker{}, &bytes.Buffer{}, brokenWriter{}, false},
	}
	for _, c := range cases {
		code := App{Getenv: env(good), Marker: c.marker, Stdout: c.stdout, Stderr: c.stderr}.Run(c.args)
		if code != term.ExitFailure {
			t.Errorf("%s: Run = %v, want %v", c.name, code, term.ExitFailure)
		}
		if buf, ok := c.stderr.(*bytes.Buffer); ok && c.reason && buf.Len() == 0 {
			t.Errorf("%s: no reason on stderr", c.name)
		}
	}
}

func TestRunRefuses(t *testing.T) {
	good := fzfEnv("q", "2")
	without := func(key string) map[string]string {
		m := fzfEnv("q", "2")
		delete(m, key)
		return m
	}
	with := func(key, value string) map[string]string {
		m := fzfEnv("q", "2")
		m[key] = value
		return m
	}
	cases := []struct {
		name string
		args []string
		env  map[string]string
		mark *fakeMarker
		want term.ExitCode
	}{
		{"no arguments", nil, good, &fakeMarker{}, term.ExitUsage},
		{"two arguments", []string{"down", "up"}, good, &fakeMarker{}, term.ExitUsage},
		{"an unknown verb", []string{"left"}, good, &fakeMarker{}, term.ExitUsage},
		{"no marker path", []string{"down"}, without(MarkerEnv), &fakeMarker{}, term.ExitFailure},
		{"a relative marker path", []string{"down"}, with(MarkerEnv, "m"), &fakeMarker{}, term.ExitFailure},
		{"no FZF_POS", []string{"down"}, without("FZF_POS"), &fakeMarker{}, term.ExitFailure},
		{"FZF_MATCH_COUNT not a number", []string{"down"}, with("FZF_MATCH_COUNT", "x"), &fakeMarker{}, term.ExitFailure},
		{"the marker unreadable", []string{"down"}, good, &fakeMarker{readErr: errors.New("denied")}, term.ExitFailure},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		code := App{Getenv: env(c.env), Marker: c.mark, Stdout: &out, Stderr: &errOut}.Run(c.args)
		if code != c.want || out.Len() != 0 || errOut.Len() == 0 {
			t.Errorf("%s: Run = %v out=%q stderr=%q, want %v, no actions and a reason", c.name, code, out.String(), errOut.String(), c.want)
		}
	}
}
