// Package historypick is _bash-history-pick, the one helper the Ctrl+R history picker's keys may
// run (Plan 00288 Task 2.1, the owner's option A). Not built yet: the tests pin its behaviour.
package historypick

import (
	"errors"
	"io"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The prompts name what Enter takes.
const (
	PromptTyped = "typed"
	PromptMatch = "match"
)

// ErrUsage is a verb the helper does not know.
var ErrUsage = errors.New("usage")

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
func Next(_ string, _ State) (Step, error) {
	return Step{}, nil
}

// Marker is the private file that records the person has left the query row.
type Marker interface {
	Exists(path string) (bool, error)
	Set(path string) error
	Clear(path string) error
}

// App runs one verb with fzf's environment.
type App struct {
	Getenv func(string) string
	Marker Marker
	Stdout io.Writer
	Stderr io.Writer
}

// Run takes the verb and the marker path.
func (a App) Run(_ []string) term.ExitCode {
	return term.ExitOK
}
