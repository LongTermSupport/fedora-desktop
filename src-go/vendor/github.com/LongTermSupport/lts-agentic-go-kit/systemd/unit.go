package systemd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
)

// UnitActive asks "systemctl is-active --quiet": a zero exit is active, a non-zero exit is the
// answer no, and only a systemctl that could not run is an error.
func (s *Systemd) UnitActive(ctx context.Context, unit string) (bool, error) {
	_, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"is-active", "--quiet", unit}})
	if err != nil {
		if exitErr, ok := errors.AsType[*execx.ExitError](err); !ok || exitErr == nil {
			return false, err
		}
	}
	return err == nil, nil
}

// UnitEnabled is the word "systemctl is-enabled" prints for a system unit (enabled, disabled,
// not-found, masked...), which it prints whatever its exit; a run that prints no word, or a
// systemctl that could not run, is an error. It asks as the caller: no root is needed.
func (s *Systemd) UnitEnabled(ctx context.Context, unit string) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"is-enabled", unit}})
	word := strings.TrimSpace(string(res.Stdout))
	if exitErr, ok := errors.AsType[*execx.ExitError](err); ok && exitErr != nil && word != "" {
		return word, nil
	}
	if err == nil && word == "" {
		err = errors.New("it printed no state")
	}
	if err != nil {
		return "", named("systemctl is-enabled "+unit, err)
	}
	return word, nil
}

// DefaultTarget is the unit the machine boots into ("systemctl get-default"), such as
// graphical.target on a desktop.
func (s *Systemd) DefaultTarget(ctx context.Context) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"get-default"}})
	if err != nil {
		return "", named("systemctl get-default", err)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// StartAsRoot starts a system unit as root. A failure, sudo's or systemctl's, is returned
// naming the command; the command's stderr has already gone to the terminal.
func (s *Systemd) StartAsRoot(ctx context.Context, root *sudo.Sudo, unit string) error {
	return named("systemctl start "+unit, root.Run(ctx, "systemctl", "start", unit))
}

// StopAsRoot stops a system unit as root. A failure is returned naming the command, as for
// StartAsRoot.
func (s *Systemd) StopAsRoot(ctx context.Context, root *sudo.Sudo, unit string) error {
	return named("systemctl stop "+unit, root.Run(ctx, "systemctl", "stop", unit))
}

// DaemonReloadAsRoot makes systemd reread its unit files and drop-ins, as root. A failure is
// returned naming the command, as for StartAsRoot.
func (s *Systemd) DaemonReloadAsRoot(ctx context.Context, root *sudo.Sudo) error {
	return named("systemctl daemon-reload", root.Run(ctx, "systemctl", "daemon-reload"))
}

// UserUnitEnvironment is the Environment= a user unit gives its process, as systemd has loaded
// it ("NAME=value" words, space-separated); a unit that sets none, or is not there, is "".
func (s *Systemd) UserUnitEnvironment(ctx context.Context, unit string) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"--user", "show", "--property=Environment", "--value", unit}})
	if err != nil {
		return "", named("systemctl --user show "+unit, err)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// SetUserScopeMemory sets a user scope's MemoryHigh and MemoryMax, in bytes, until the user
// manager stops ("systemctl --user set-property --runtime").
func (s *Systemd) SetUserScopeMemory(ctx context.Context, scope string, high, maxBytes int64) error {
	_, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{
		"--user", "set-property", "--runtime", scope,
		"MemoryHigh=" + strconv.FormatInt(high, 10), "MemoryMax=" + strconv.FormatInt(maxBytes, 10),
	}})
	return named("systemctl --user set-property "+scope, err)
}

func named(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", what, err)
}
