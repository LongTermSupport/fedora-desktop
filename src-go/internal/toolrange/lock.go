package toolrange

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/releasever"
)

var (
	// ErrLock is a lock file that cannot be trusted as it stands.
	ErrLock = errors.New("the lock file is damaged")
	// ErrPending is a run that was cut short: its entry is still pending.
	ErrPending = errors.New("an earlier update was not finished")
	// ErrNothing is a step with no entry to act on.
	ErrNothing = errors.New("there is no such entry")
)

// LegacyPin is the key id of an entry made from this repository's pin, not from a signature.
const LegacyPin = "legacy-pin"

// Entry is one version of a tool on this host.
type Entry struct {
	Version releasever.Version `json:"version"`
	Commit  string             `json:"commit"`
	KeyID   string             `json:"key"`
	Sums    map[string]string  `json:"sums"`
	// With is the version of each following tool this one goes with.
	With map[string]releasever.Version `json:"with,omitempty"`
	// Facts are what the plays read about this version, from its signed identity file.
	Facts map[string]any `json:"facts,omitempty"`
}

// State is one tool on this host. Its methods return the next state and write nothing.
type State struct {
	Confirmed *Entry `json:"confirmed,omitempty"` // installed, and its probes passed
	Pending   *Entry `json:"pending,omitempty"`   // being installed
	Previous  *Entry `json:"previous,omitempty"`  // what Confirmed replaced
	// Held are versions this host does not take.
	Held []releasever.Version `json:"held,omitempty"`
}

// Locked is what Resolve compares with. A host with nothing confirmed can still hold versions back.
func (s State) Locked() *Locked {
	if s.Confirmed == nil {
		return &Locked{Held: s.Held}
	}
	c := s.Confirmed
	return &Locked{Version: c.Version, Sums: c.Sums, Held: s.Held, SomeFiles: c.KeyID == LegacyPin}
}

// Propose makes e the pending entry.
func (s State) Propose(e Entry) (State, error) {
	if s.Pending != nil {
		return s, fmt.Errorf("%w: %s is pending", ErrPending, s.Pending.Version)
	}
	s.Pending = &e
	return s, nil
}

// Confirm makes the pending entry the confirmed one. After a rollback there is nothing older to
// go back to.
func (s State) Confirm() (State, error) {
	if s.Pending == nil {
		return s, fmt.Errorf("%w: nothing is pending", ErrNothing)
	}
	if s.rollingBack() {
		s.Previous = nil
	} else {
		s.Previous = s.Confirmed
	}
	s.Confirmed, s.Pending = s.Pending, nil
	return s, nil
}

// Drop gives the pending entry up. The confirmed version is wanted again, so it is not held.
func (s State) Drop() State {
	s.Pending = nil
	if s.Confirmed != nil {
		return s.Release(s.Confirmed.Version)
	}
	return s
}

// RollBack makes the entry before the confirmed one pending, and holds the confirmed version.
func (s State) RollBack() (State, error) {
	if s.Previous == nil || s.Confirmed == nil {
		return s, fmt.Errorf("%w: no version before this one is known", ErrNothing)
	}
	next, err := s.Propose(*s.Previous)
	if err != nil {
		return s, err
	}
	return next.Hold(s.Confirmed.Version), nil
}

func (s State) rollingBack() bool {
	return s.Previous != nil && s.Pending.Version == s.Previous.Version
}

// Hold keeps v off this host until Release.
func (s State) Hold(v releasever.Version) State {
	if !slices.Contains(s.Held, v) {
		s.Held = append(slices.Clone(s.Held), v)
	}
	return s
}

// Release ends a Hold.
func (s State) Release(v releasever.Version) State {
	s.Held = slices.DeleteFunc(slices.Clone(s.Held), func(h releasever.Version) bool { return h == v })
	return s
}

// Lock is every tool's State, by tool name.
type Lock map[string]State

// ReadLock reads the lock file. No file is a host that has no lock yet; an empty or damaged one
// is ErrLock.
func ReadLock(path string) (Lock, error) {
	data, err := os.ReadFile(path)
	if fsx.Absent(err) {
		return Lock{}, nil
	}
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var l Lock
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrLock, path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: %s has more after its end", ErrLock, path)
	}
	if l == nil {
		return nil, fmt.Errorf("%w: %s holds null", ErrLock, path)
	}
	for tool, s := range l {
		for _, e := range []*Entry{s.Confirmed, s.Pending, s.Previous} {
			if e == nil {
				continue
			}
			if err := e.check(); err != nil {
				return nil, fmt.Errorf("%w: %s: %s: %w", ErrLock, path, tool, err)
			}
		}
	}
	return l, nil
}

func (e Entry) check() error {
	switch {
	case e.Version == releasever.Version{}:
		return errors.New("an entry with no version")
	case !fullCommit.MatchString(e.Commit) && (e.KeyID != LegacyPin || e.Commit != ""): // teamchat's pin names none
		return fmt.Errorf("%s: %q is no full commit id", e.Version, e.Commit)
	case e.KeyID == "":
		return fmt.Errorf("%s names no key", e.Version)
	case len(e.Sums) == 0:
		return fmt.Errorf("%s has no sums", e.Version)
	}
	for name, sum := range e.Sums {
		if !sumLine.MatchString(sum + "  " + name) {
			return fmt.Errorf("%s: %q %q is not a file's sum", e.Version, name, sum)
		}
	}
	return nil
}

// Text is the lock file's content.
func (l Lock) Text() ([]byte, error) {
	data, err := json.MarshalIndent(l, "", "  ")
	return append(data, '\n'), err
}
