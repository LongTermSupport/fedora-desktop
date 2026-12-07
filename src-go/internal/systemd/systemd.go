// Package systemd is the tools' generic view of systemd: systemctl and busctl asked about units
// by name or glob, whatever the units are. The names of a product's units and clients belong to
// that product's own package (ccy-teams': internal/teams/teamsystemd).
package systemd

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
)

const systemctlBin = "systemctl"

// HomeserverUp is UnitState's answer for a unit that is running; any other answer is
// "down (<systemd's word>)".
const HomeserverUp = "up"

// ActiveStateActive is the ActiveState systemd gives a started unit: what is-active prints, the
// ACTIVE column of list-units, and the ActiveState property of a unit on D-Bus.
const ActiveStateActive = "active"

// Systemd runs systemctl and busctl through a Runner.
type Systemd struct {
	Runner execx.Runner
}

// ServiceLine is one line of "systemctl list-units": the unit, its load, active and sub states,
// and the description (the rest of the line).
type ServiceLine struct {
	Name, Load, Active, Sub, Description string
}

// CanReboot asks logind whether this account may reboot with nobody to authenticate. It is
// busctl's reply as printed (s "yes"), together with busctl's error and its words on failure.
func (s *Systemd) CanReboot(ctx context.Context) (string, error) {
	return execx.Combined(ctx, s.Runner, execx.Cmd{Name: "busctl", Args: []string{
		"--system", "call", "org.freedesktop.login1", "/org/freedesktop/login1",
		"org.freedesktop.login1.Manager", "CanReboot",
	}})
}

// Reboot asks systemd to reboot, streaming systemctl's own words to out. The runner's error
// comes back as it is, so a caller can read the exit code of a refusal.
func (s *Systemd) Reboot(ctx context.Context, out io.Writer) error {
	_, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"reboot"}, Stdout: out, Stderr: out})
	return err
}

// ListServices lists the service units whose names match pattern (a glob), loaded or not.
func (s *Systemd) ListServices(ctx context.Context, pattern string) ([]ServiceLine, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{
		"list-units", "--all", "--plain", "--no-legend", "--type=service", pattern,
	}})
	if err != nil {
		return nil, err
	}
	var lines []ServiceLine
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		l := ServiceLine{Name: fields[0]}
		rest := []*string{&l.Load, &l.Active, &l.Sub}
		for i, field := range fields[1:] {
			if i >= len(rest) {
				l.Description = strings.Join(fields[1+len(rest):], " ")
				break
			}
			*rest[i] = field
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// UnitState is "up", or "down (<systemd's word>)", for a unit named whole. A non-zero is-active
// exit is the answer, not a failure; only a systemctl that could not run is an error.
func (s *Systemd) UnitState(ctx context.Context, unit string) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"is-active", unit}})
	state := strings.TrimSpace(string(res.Stdout))
	if err != nil {
		if exitErr, ok := errors.AsType[*execx.ExitError](err); !ok || exitErr == nil {
			return "", err
		}
	}
	return StateWord(state), nil
}

// StateWord is UnitState's answer for the word systemd gives a unit's active state (the ACTIVE
// column of list-units, or what is-active prints): "up" for active, else the word in
// "down (...)". A list-units pass already carries it for every unit, so a caller that has one
// does not ask is-active once more per team.
func StateWord(active string) string {
	switch active {
	case ActiveStateActive:
		return HomeserverUp
	case "":
		return "down (unknown)"
	}
	return "down (" + active + ")"
}
