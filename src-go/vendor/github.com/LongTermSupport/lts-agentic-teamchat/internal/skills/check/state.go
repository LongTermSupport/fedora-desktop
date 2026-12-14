package check

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

// The state file's errors.
var (
	ErrNoState = errors.New("no skill check has run yet")
	ErrState   = errors.New("the skill check state file cannot be read or written")
)

// NameOther is the name of a failure that is none of the named ones; its Message says what it was.
const NameOther = "ErrOther"

const (
	stateFile = "last-check.json"
	stateMode = 0o644
)

// State is the last check, kept beside the store: the fact `teamchat status` shows.
type State struct {
	Time    time.Time `json:"time"`
	Outcome Outcome   `json:"outcome"`
	// Version is the skills version in use after the check.
	Version string `json:"version"`
	// Error names the failure of a failed check; Message is its text.
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
	// Signer identifies the pinned signer the check ran under.
	Signer string `json:"signer"`
	// Accepted maps each tag ref accepted so far to its object, so a moved tag is seen.
	Accepted map[string]string `json:"accepted,omitempty"`
}

// StatePath is the state file in dir.
func StatePath(dir string) string { return filepath.Join(dir, stateFile) }

// ReadState reads the last check's state: ErrNoState when none ran, ErrState when the file is
// unreadable or not a state.
func ReadState(dir string) (State, error) {
	b, err := os.ReadFile(StatePath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return State{}, ErrNoState
	}
	if err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrState, err)
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, fmt.Errorf("%w: %s: %w", ErrState, StatePath(dir), err)
	}
	return s, nil
}

// writeState replaces the state file by renaming a complete new one over it.
func writeState(dir string, s State) error {
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrState, err)
	}
	tmp, err := os.CreateTemp(dir, ".state-")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrState, err)
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		return stateFailure(err, tmp)
	}
	if err := tmp.Chmod(stateMode); err != nil {
		return stateFailure(err, tmp)
	}
	if err := tmp.Sync(); err != nil {
		return stateFailure(err, tmp)
	}
	if err := tmp.Close(); err != nil {
		return stateFailure(err, tmp)
	}
	if err := os.Rename(tmp.Name(), StatePath(dir)); err != nil {
		return stateFailure(err, tmp)
	}
	return nil
}

// stateFailure closes and removes the temporary file and wraps err.
func stateFailure(err error, tmp *os.File) error {
	closeErr := tmp.Close()
	if errors.Is(closeErr, os.ErrClosed) {
		closeErr = nil
	}
	return fmt.Errorf("%w: %w", ErrState, errors.Join(err, closeErr, os.Remove(tmp.Name())))
}

// names are the failures a check names, each by its Go name.
var names = []struct {
	name string
	err  error
}{
	{"ErrUnsigned", fetch.ErrUnsigned},
	{"ErrWrongSigner", fetch.ErrWrongSigner},
	{"ErrLightweight", fetch.ErrLightweight},
	{"ErrTagMoved", fetch.ErrTagMoved},
	{"ErrNotATag", fetch.ErrNotATag},
	{"ErrNotStable", fetch.ErrNotStable},
	{"ErrMalformedTag", fetch.ErrMalformedTag},
	{"ErrNoStableTag", fetch.ErrNoStableTag},
	{"ErrUnverified", fetch.ErrUnverified},
	{"ErrIncomplete", skills.ErrIncomplete},
	{"ErrChanged", store.ErrChanged},
	{"ErrVersion", store.ErrVersion},
}

// Name is the name of the failure err is, or NameOther.
func Name(err error) string {
	for _, n := range names {
		if errors.Is(err, n.err) {
			return n.name
		}
	}
	return NameOther
}
