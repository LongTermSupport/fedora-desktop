package systemd

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
)

// The statuses systemctl's manual gives is-active (Exit status, the LSB table): 0 for an active
// unit, 3 for a unit that is not active, 4 for no such unit. Status 1 is is-failed's, 2 is unused.
const (
	statusNotActive  = 3
	statusNoSuchUnit = 4
)

// notActive is whether err is systemctl ending itself with a status the manual gives is-active
// for a unit that is not running. Any other status, a signal, or a systemctl that could not run
// is not an answer.
func notActive(err error) bool {
	exitErr, ok := errors.AsType[*execx.ExitError](err)
	return ok && exitErr.Signal == 0 && (exitErr.Code == statusNotActive || exitErr.Code == statusNoSuchUnit)
}

// UnitActive asks "systemctl is-active --quiet": a zero exit is active, the manual's statuses for
// a unit that is not active (3) or not there (4) are the answer no, and any other status, a
// systemctl that could not run, or one that a signal ended before it answered, is an error.
func (s *Systemd) UnitActive(ctx context.Context, unit string) (bool, error) {
	_, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"is-active", "--quiet", unit}})
	if err != nil && !notActive(err) {
		return false, err
	}
	return err == nil, nil
}

// UnitEnabled is the word "systemctl is-enabled" prints for a system unit (enabled, disabled,
// not-found, masked...), which it prints whatever its exit; a run that prints no word, or a
// systemctl that could not run, is an error. It asks as the caller: no root is needed.
func (s *Systemd) UnitEnabled(ctx context.Context, unit string) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"is-enabled", unit}})
	word := strings.TrimSpace(string(res.Stdout))
	if exitErr, ok := errors.AsType[*execx.ExitError](err); ok && exitErr != nil && exitErr.Signal == 0 && word != "" {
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

// loginName is what systemctl -M takes as a user: an empty one would address the caller's own
// manager, and "@", ":" or "/" would address a machine, not a login.
var loginName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// StartUserUnit starts a unit in another user's manager ("systemctl --user -M <user>@ start"),
// which root may do for any user. A user that is not a login name, or a unit that is empty or
// begins with "-" (systemctl would read it as an option), is refused and nothing runs. A failure
// is returned naming the command.
func (s *Systemd) StartUserUnit(ctx context.Context, user, unit string) error {
	if !loginName.MatchString(user) {
		return fmt.Errorf("systemctl --user start %s: %q is not a login name", unit, user)
	}
	if unit == "" || strings.HasPrefix(unit, "-") {
		return fmt.Errorf("systemctl --user -M %s@ start: %q is not a unit name", user, unit)
	}
	machine := user + "@"
	_, err := s.Runner.Run(ctx, execx.Cmd{Name: systemctlBin, Args: []string{"--user", "-M", machine, "start", unit}})
	return named("systemctl --user -M "+machine+" start "+unit, err)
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
