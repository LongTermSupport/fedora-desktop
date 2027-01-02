// Package historypick is _bash-history-pick, the one helper the Ctrl+R history picker's keys may
// run (Plan 00288 Task 2.1, the owner's option A: one named helper whose tests prove every output
// is only a move or a prompt). The picker binds Down and Up to fzf's transform of this helper, so
// the typed query is the starting row:
//
//   - Down from the query row selects the first match without moving, also when it is the only
//     match (fzf fires no focus event then), marks that the person left the query row, and says
//     on the prompt that Enter takes this match. Down from a match is fzf's own down.
//   - Up from the first match, after leaving the query row, returns to it: the mark is cleared
//     and the prompt says Enter takes what was typed. Up below the first match is fzf's own up;
//     Up on the query row does nothing.
//   - An empty query has no query row: Down and Up are fzf's own moves.
//
// The mark is the private file whose path the picker exports in MarkerEnv; the picker reads it
// after fzf ends to choose between the query and the match. fzf gives the query, the cursor
// position and the match count in FZF_QUERY, FZF_POS and FZF_MATCH_COUNT.
package historypick

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The prompts name what Enter takes.
const (
	PromptTyped = "history [Enter: as typed]> "
	PromptMatch = "history [Enter: this match]> "
)

// The pointer is the one sign of a selection (the picker draws no highlighted line): blank on
// the typed row, a bar on a match.
const (
	PointerNone  = " "
	PointerMatch = "▌"
)

// actionMatch and actionTyped move the pointer and say what Enter takes.
const (
	actionMatch = "change-pointer(" + PointerMatch + ")+change-prompt(" + PromptMatch + ")"
	actionTyped = "change-pointer(" + PointerNone + ")+change-prompt(" + PromptTyped + ")"
)

// MarkerEnv names the environment variable that holds the marker's path.
const MarkerEnv = "__history_search_moved"

// ErrUsage is a verb the helper does not know.
var ErrUsage = errors.New("usage: _bash-history-pick down|up")

// State is what fzf tells the helper, and whether the person has left the query row.
type State struct {
	Query   string
	Pos     int
	Matches int
	Moved   bool
}

// Step is the fzf actions to print and whether the person is off the query row afterwards.
type Step struct {
	Actions string
	Moved   bool
}

// Next is the step a verb takes from s.
func Next(verb string, s State) (Step, error) {
	switch verb {
	case "down":
		return down(s), nil
	case "up":
		return up(s), nil
	}
	return Step{}, fmt.Errorf("%w: unknown verb %q", ErrUsage, verb)
}

func down(s State) Step {
	switch {
	case s.Matches == 0:
		return Step{Moved: s.Moved}
	case s.Query != "" && !s.Moved:
		return Step{Actions: actionMatch, Moved: true}
	}
	return Step{Actions: "down", Moved: s.Moved}
}

func up(s State) Step {
	switch {
	case s.Query == "":
		return Step{Actions: "up", Moved: s.Moved}
	case !s.Moved:
		return Step{}
	case s.Pos <= 1:
		return Step{Actions: actionTyped}
	}
	return Step{Actions: "up", Moved: true}
}

// Marker is the private file that records the person has left the query row.
type Marker interface {
	Exists(path string) (bool, error)
	Set(path string) error
	Clear(path string) error
}

// FileMarker is the Marker on the file system.
type FileMarker struct{}

// Exists reports whether the marker file is there.
func (FileMarker) Exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, fmt.Errorf("read the marker: %w", err)
}

// Set creates the marker file, readable by its owner only.
func (FileMarker) Set(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("set the marker: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("set the marker: %w", err)
	}
	return nil
}

// Clear removes the marker file; one that is not there is already clear.
func (FileMarker) Clear(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear the marker: %w", err)
	}
	return nil
}

// App runs one verb with fzf's environment.
type App struct {
	Getenv func(string) string
	Marker Marker
	Stdout io.Writer
	Stderr io.Writer
}

// Run takes the verb, prints the fzf actions on stdout and keeps the marker. A refusal prints
// a reason on stderr and no actions.
func (a App) Run(args []string) term.ExitCode {
	if len(args) != 1 {
		return a.refuse(term.ExitUsage, ErrUsage)
	}
	if args[0] == "--help" || args[0] == "-h" {
		if _, err := fmt.Fprintf(a.Stdout, "%s\nThe Ctrl+R history picker's Down and Up, run by fzf; prints fzf actions.\n", ErrUsage); err != nil {
			return a.refuse(term.ExitFailure, fmt.Errorf("print the usage: %w", err))
		}
		return term.ExitOK
	}
	if _, err := Next(args[0], State{}); err != nil {
		return a.refuse(term.ExitUsage, err)
	}
	path, s, err := a.state()
	if err != nil {
		return a.refuse(term.ExitFailure, err)
	}
	step, err := Next(args[0], s)
	if err != nil {
		return a.refuse(term.ExitUsage, err)
	}
	if err := a.keep(path, s.Moved, step.Moved); err != nil {
		return a.refuse(term.ExitFailure, err)
	}
	if _, err := io.WriteString(a.Stdout, step.Actions); err != nil {
		return a.refuse(term.ExitFailure, fmt.Errorf("print the actions: %w", err))
	}
	return term.ExitOK
}

// state reads fzf's environment and the marker.
func (a App) state() (string, State, error) {
	path := a.Getenv(MarkerEnv)
	if !filepath.IsAbs(path) {
		return "", State{}, fmt.Errorf("%s must be an absolute path, got %q", MarkerEnv, path)
	}
	pos, err := number(a.Getenv, "FZF_POS")
	if err != nil {
		return "", State{}, err
	}
	matches, err := number(a.Getenv, "FZF_MATCH_COUNT")
	if err != nil {
		return "", State{}, err
	}
	moved, err := a.Marker.Exists(path)
	if err != nil {
		return "", State{}, err
	}
	return path, State{Query: a.Getenv("FZF_QUERY"), Pos: pos, Matches: matches, Moved: moved}, nil
}

// keep sets or clears the marker when the step changes it.
func (a App) keep(path string, was, now bool) error {
	switch {
	case now && !was:
		return a.Marker.Set(path)
	case was && !now:
		return a.Marker.Clear(path)
	}
	return nil
}

func number(getenv func(string) string, name string) (int, error) {
	n, err := strconv.Atoi(getenv(name))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s from fzf must be a number, got %q", name, getenv(name))
	}
	return n, nil
}

func (a App) refuse(code term.ExitCode, err error) term.ExitCode {
	if _, werr := fmt.Fprintf(a.Stderr, "_bash-history-pick: %v\n", err); werr != nil {
		return term.ExitFailure
	}
	return code
}
