// Package desktopenv is the environment a desktop application is started with when a tool
// starts one for the person at the desktop (issue #587, rule project_desktop_launch_caller_env).
//
// A process that starts an application hands it its own environment, and a user scope
// (systemd-run --user --scope) is forked by systemd-run, so it does too: a deploy or an agent
// that reopened Lightning gave it the agent's CLAUDE_CODE_* token and exported BASH_FUNC_*
// helpers, and none of the session's QT_IM_MODULE, XMODIFIERS or XDG_SESSION_* variables. The
// desktop session imports its variables into the user's systemd manager, which starts the
// session's own services with them, so that environment is the one to start an application
// with, and nothing of the caller's.
//
//	D1 Read is the environment the user manager gives a transient service (printenv -0 run by
//	   systemd-run --user --pipe), read byte for byte, without the variables systemd sets for
//	   that one unit (INVOCATION_ID, SYSTEMD_EXEC_PID, MANAGERPID, JOURNAL_STREAM,
//	   MEMORY_PRESSURE_*).
//	D2 It holds nothing of the caller's environment: the caller hands it to a command with
//	   CleanEnv set.
//	D3 It is refused, naming why, when the probe fails, when an entry is not NAME=value, when
//	   the manager holds no graphical session (DBUS_SESSION_BUS_ADDRESS, XDG_RUNTIME_DIR, and
//	   WAYLAND_DISPLAY or DISPLAY), or when it holds an agent's variable (CLAUDE_CODE_*,
//	   BASH_FUNC_*), which someone imported into it; a refusal names variables, never values.
package desktopenv

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// unitOwn are the variables systemd sets for the one transient unit that read the environment.
var unitOwn = []string{"INVOCATION_ID", "SYSTEMD_EXEC_PID", "MANAGERPID", "JOURNAL_STREAM", "MEMORY_PRESSURE_WATCH", "MEMORY_PRESSURE_WRITE"}

// agentPrefixes are the names of an agent's session that must never reach a desktop application.
var agentPrefixes = []string{"CLAUDE_CODE_", "BASH_FUNC_"}

// ErrRefused is an environment Read will not hand an application.
var ErrRefused = errors.New("the user manager's environment cannot start a desktop application")

// Read is the user manager's environment (D1-D3).
func Read(ctx context.Context, r execx.Runner) ([]string, error) {
	res, err := r.Run(ctx, execx.Cmd{Name: "systemd-run", Args: []string{
		"--user", "--pipe", "--wait", "--quiet", "--collect", "--", "printenv", "-0",
	}})
	if err != nil {
		return nil, fmt.Errorf("reading the user manager's environment (systemd-run --user -- printenv): %w", err)
	}
	var env []string
	names := map[string]bool{}
	for i, kv := range strings.Split(strings.TrimSuffix(string(res.Stdout), "\x00"), "\x00") {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("%w: entry %d of its answer is not NAME=value", ErrRefused, i+1)
		}
		for _, p := range agentPrefixes {
			if strings.HasPrefix(name, p) {
				return nil, fmt.Errorf("%w: it holds %s, an agent's variable imported into it from an agent's shell; "+
					"a new desktop login starts the manager clean", ErrRefused, name)
			}
		}
		if slices.Contains(unitOwn, name) {
			continue
		}
		names[name] = true
		env = append(env, kv)
	}
	var missing []string
	for _, need := range []string{"DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"} {
		if !names[need] {
			missing = append(missing, need)
		}
	}
	if !names["WAYLAND_DISPLAY"] && !names["DISPLAY"] {
		missing = append(missing, "WAYLAND_DISPLAY or DISPLAY")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: it holds no graphical session (no %s); log in to the desktop and run again",
			ErrRefused, strings.Join(missing, ", no "))
	}
	return env, nil
}
