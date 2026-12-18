package historypick

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	toMatch = "change-prompt(" + PromptMatch + ")"
	toTyped = "change-prompt(" + PromptTyped + ")"
)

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
	set     bool
	readErr error
	calls   []string
}

func (f *fakeMarker) Exists(path string) (bool, error) {
	f.calls = append(f.calls, "exists "+path)
	return f.set, f.readErr
}

func (f *fakeMarker) Set(path string) error {
	f.calls = append(f.calls, "set "+path)
	f.set = true
	return nil
}

func (f *fakeMarker) Clear(path string) error {
	f.calls = append(f.calls, "clear "+path)
	f.set = false
	return nil
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestRunPrintsTheActionsAndKeepsTheMarker(t *testing.T) {
	marker := &fakeMarker{}
	var out, errOut bytes.Buffer
	code := App{
		Getenv: env(map[string]string{"FZF_QUERY": "git st", "FZF_POS": "1", "FZF_MATCH_COUNT": "1"}),
		Marker: marker, Stdout: &out, Stderr: &errOut,
	}.Run([]string{"down", "/private/m"})
	if code != term.ExitOK || out.String() != toMatch || !marker.set {
		t.Errorf("Run down = %v out=%q marker=%v stderr=%q", code, out.String(), marker.set, errOut.String())
	}

	out.Reset()
	code = App{
		Getenv: env(map[string]string{"FZF_QUERY": "git st", "FZF_POS": "1", "FZF_MATCH_COUNT": "1"}),
		Marker: marker, Stdout: &out, Stderr: &errOut,
	}.Run([]string{"up", "/private/m"})
	if code != term.ExitOK || out.String() != toTyped || marker.set {
		t.Errorf("Run up = %v out=%q marker=%v", code, out.String(), marker.set)
	}
}

func TestRunRefuses(t *testing.T) {
	good := map[string]string{"FZF_QUERY": "q", "FZF_POS": "1", "FZF_MATCH_COUNT": "2"}
	cases := []struct {
		name string
		args []string
		env  map[string]string
		mark *fakeMarker
		want term.ExitCode
	}{
		{"no arguments", nil, good, &fakeMarker{}, term.ExitUsage},
		{"no marker path", []string{"down"}, good, &fakeMarker{}, term.ExitUsage},
		{"a relative marker path", []string{"down", "m"}, good, &fakeMarker{}, term.ExitUsage},
		{"an unknown verb", []string{"left", "/m"}, good, &fakeMarker{}, term.ExitUsage},
		{"no FZF_POS", []string{"down", "/m"}, map[string]string{"FZF_QUERY": "q", "FZF_MATCH_COUNT": "2"}, &fakeMarker{}, term.ExitFailure},
		{"FZF_MATCH_COUNT not a number", []string{"down", "/m"}, map[string]string{"FZF_QUERY": "q", "FZF_POS": "1", "FZF_MATCH_COUNT": "x"}, &fakeMarker{}, term.ExitFailure},
		{"the marker unreadable", []string{"down", "/m"}, good, &fakeMarker{readErr: errors.New("denied")}, term.ExitFailure},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		code := App{Getenv: env(c.env), Marker: c.mark, Stdout: &out, Stderr: &errOut}.Run(c.args)
		if code != c.want || out.Len() != 0 || errOut.Len() == 0 {
			t.Errorf("%s: Run = %v out=%q stderr=%q, want %v, no actions and a reason", c.name, code, out.String(), errOut.String(), c.want)
		}
	}
}
