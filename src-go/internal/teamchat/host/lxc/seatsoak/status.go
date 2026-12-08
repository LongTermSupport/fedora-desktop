package seatsoak

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrStatus is `hooks-daemon status` output this package cannot read.
var ErrStatus = errors.New("seatsoak: unreadable hooks-daemon status")

// ErrUnstable is a soak whose samples show the daemon lost, restarted or short of listeners.
var ErrUnstable = errors.New("seatsoak: the seat's hooks daemon did not stay up")

// Where a sample was taken: the session unit's own environment, or the documented maintenance
// command from the host.
const (
	FromSession = "session"
	FromAttach  = "lxc-attach"
)

// Listeners is the daemon's per-event listener line: Shown when status printed one (the relay
// or nc transport is on), Bound of Wired sockets bound; Wired 0 with Shown is "events dir not
// found".
type Listeners struct {
	Shown        bool
	Bound, Wired int
}

// Status is what `hooks-daemon status` says of the daemon.
type Status struct {
	Running      bool
	PID          int
	SocketExists bool
	Listeners    Listeners
}

// Sample is one status, and where it was asked.
type Sample struct {
	From   string
	Status Status
}

// ParseStatus reads `hooks-daemon status` output: a RUNNING daemon must name its PID.
func ParseStatus(text string) (Status, error) {
	var s Status
	seen := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch {
		case line == "Daemon: RUNNING":
			s.Running, seen = true, true
		case line == "Daemon: NOT RUNNING":
			seen = true
		case strings.HasPrefix(line, "PID: "):
			pid, err := strconv.Atoi(strings.TrimPrefix(line, "PID: "))
			if err != nil {
				return Status{}, fmt.Errorf("%w: %q", ErrStatus, line)
			}
			s.PID = pid
		case strings.HasPrefix(line, "Socket: "):
			s.SocketExists = strings.HasSuffix(line, "(exists)")
		case strings.HasPrefix(line, "Per-event listeners: "):
			l, err := parseListeners(strings.TrimPrefix(line, "Per-event listeners: "))
			if err != nil {
				return Status{}, err
			}
			s.Listeners = l
		}
	}
	if !seen || s.Running && s.PID == 0 {
		return Status{}, fmt.Errorf("%w: no daemon state or no PID in %q", ErrStatus, text)
	}
	return s, nil
}

// parseListeners reads "<bound>/<wired> ..." after the listener line's label; any other text
// ("transport enabled but events dir not found") is a shown line with nothing bound.
func parseListeners(rest string) (Listeners, error) {
	words := strings.Fields(rest)
	if len(words) == 0 || !strings.Contains(words[0], "/") {
		return Listeners{Shown: true}, nil
	}
	bound, wired, found := strings.Cut(words[0], "/")
	b, errB := strconv.Atoi(bound)
	w, errW := strconv.Atoi(wired)
	if !found || errB != nil || errW != nil {
		return Listeners{}, fmt.Errorf("%w: listeners %q", ErrStatus, rest)
	}
	return Listeners{Shown: true, Bound: b, Wired: w}, nil
}

// Judge passes samples that all show one running daemon, one PID from both sides, its socket
// there, and every wired listener bound whenever status shows listeners.
func Judge(samples []Sample) error {
	if len(samples) == 0 {
		return fmt.Errorf("%w: no samples", ErrUnstable)
	}
	first := samples[0].Status.PID
	for i, s := range samples {
		st := s.Status
		switch {
		case !st.Running:
			return fmt.Errorf("%w: sample %d (%s): NOT RUNNING", ErrUnstable, i, s.From)
		case st.PID != first:
			return fmt.Errorf("%w: sample %d (%s): PID %d, the first was %d", ErrUnstable, i, s.From, st.PID, first)
		case !st.SocketExists:
			return fmt.Errorf("%w: sample %d (%s): the socket is missing", ErrUnstable, i, s.From)
		case st.Listeners.Shown && (st.Listeners.Wired == 0 || st.Listeners.Bound < st.Listeners.Wired):
			return fmt.Errorf("%w: sample %d (%s): %d of %d listeners bound", ErrUnstable, i, s.From, st.Listeners.Bound, st.Listeners.Wired)
		}
	}
	return nil
}
