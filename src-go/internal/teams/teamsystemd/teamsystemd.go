// Package teamsystemd is ccy-teams' view of systemd, over the generic wrapper in
// the kit's systemd: the agent-bus (v1) homeserver units, and the launch of Element or Lightning
// in a scope of its own. The names of this desktop's units and clients live here, never in the
// wrapper.
package teamsystemd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/desktopenv"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/systemd"
)

const (
	unitPrefix = "agent-bus-hs@"
	unitSuffix = ".service"
	tailLines  = 5
)

// Systemd is the generic wrapper with ccy-teams' questions added.
type Systemd struct {
	systemd.Systemd
}

// New is a Systemd running its commands through r.
func New(r execx.Runner) *Systemd {
	return &Systemd{Systemd: systemd.Systemd{Runner: r}}
}

// Unit is one agent-bus homeserver unit as "systemctl list-units" shows it: the unit, its team,
// its load, active and sub states, and the description (the rest of the line).
type Unit struct {
	Name, Team, Load, Active, Sub, Description string
}

// HomeserverUnits lists every agent-bus-hs@* service unit systemd knows, loaded or not.
func (s *Systemd) HomeserverUnits(ctx context.Context) ([]Unit, error) {
	lines, err := s.ListServices(ctx, unitPrefix+"*")
	if err != nil {
		return nil, fmt.Errorf("systemctl could not list the agent-bus homeserver units: %w", err)
	}
	var units []Unit
	for _, l := range lines {
		if !strings.HasPrefix(l.Name, unitPrefix) || !strings.HasSuffix(l.Name, unitSuffix) {
			continue
		}
		units = append(units, Unit{
			Name: l.Name, Team: strings.TrimSuffix(strings.TrimPrefix(l.Name, unitPrefix), unitSuffix),
			Load: l.Load, Active: l.Active, Sub: l.Sub, Description: l.Description,
		})
	}
	return units, nil
}

// HomeserverState is "up", or "down (<systemd's word>)". A non-zero is-active exit is the
// answer, not a failure; only a systemctl that could not run is an error.
func (s *Systemd) HomeserverState(ctx context.Context, team string) (string, error) {
	return s.UnitState(ctx, unitPrefix+team+unitSuffix)
}

// Launch is one start of a team's Matrix client. PID makes the scope's unit name unique per
// run of the tool.
type Launch struct {
	Team    string
	Client  string // the client's name as a person reads it: Element, Lightning
	Desktop string // the team's launcher for that client (.desktop file)
	PID     int
	Log     string
}

// LaunchError is a failed launch, with the end of the log for the person to see. When the log
// could not be read for its tail, Tail is empty and TailErr says why.
type LaunchError struct {
	Client  string
	Log     string
	Tail    string
	TailErr error
	Err     error
}

func (e *LaunchError) Error() string {
	msg := fmt.Sprintf("%s did not start; its messages are in %s: %v", e.Client, e.Log, e.Err)
	if e.TailErr != nil {
		msg += fmt.Sprintf(" (and the log could not be read: %v)", e.TailErr)
	}
	return msg
}

// Unwrap exposes the underlying failure.
func (e *LaunchError) Unwrap() error { return e.Err }

// LaunchClient starts a team's Matrix client (Element, Lightning) as the desktop would,
// independent of this terminal: in its own user scope (closing a terminal tab ends everything
// in the tab's scope) and its own session (no hangup), with its chatter (Electron logs a great
// deal) appended to the log file, not among the picker's lines. gio returns once the client is
// started, so a non-zero exit is a failed launch.
func (s *Systemd) LaunchClient(ctx context.Context, l Launch) error {
	// The scope is forked by systemd-run, so the client would get this process's environment,
	// an agent's when an agent runs ccy-teams: it gets the desktop session's alone (issue #587).
	session, err := desktopenv.Read(ctx, s.Runner)
	if err != nil {
		return fmt.Errorf("start %s for team %s: %w", l.Client, l.Team, err)
	}
	if err := os.MkdirAll(filepath.Dir(l.Log), 0o750); err != nil {
		return fmt.Errorf("create the %s log directory: %w", l.Client, err)
	}
	logFile, err := os.OpenFile(l.Log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open the %s log: %w", l.Client, err)
	}
	_, runErr := s.Runner.Run(ctx, execx.Cmd{
		Name: "systemd-run",
		Args: []string{
			"--user", "--scope", "--quiet", "--collect",
			"--unit", "ccy-teams-" + strings.ToLower(l.Client) + "-" + l.Team + "-" + strconv.Itoa(l.PID),
			"--description", l.Client + " for agent team " + l.Team, "--",
			"setsid", "-w", "gio", "launch", l.Desktop,
		},
		Env:      session,
		CleanEnv: true,
		Stdout:   logFile,
		Stderr:   logFile,
	})
	if closeErr := logFile.Close(); closeErr != nil {
		return fmt.Errorf("close the %s log: %w", l.Client, closeErr)
	}
	if runErr == nil {
		return nil
	}
	tail, tailErr := logTail(l.Client, l.Log)
	return &LaunchError{Client: l.Client, Log: l.Log, Tail: tail, TailErr: tailErr, Err: runErr}
}

// logTail is the last few lines of the client's log, or why they could not be read.
func logTail(client, path string) (string, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("read the %s log: %w", client, err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	return strings.Join(lines, "\n"), nil
}
