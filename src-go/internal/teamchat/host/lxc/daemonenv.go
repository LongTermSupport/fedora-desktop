package lxc

import (
	"fmt"
	"path"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/guestfacts"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

// DaemonEnvFile is the hooks daemon's environment file in a checkout, which its init.sh
// sources before every hook's start, status and stop.
const DaemonEnvFile = ".claude/hooks-daemon.env"

// maxDaemonEnv bounds the read of a seat's daemon environment file.
const maxDaemonEnv = 64 << 10

// stepDaemonEnv is the step of a start or restart refused for its daemon environment file.
const stepDaemonEnv = "daemon-env"

// daemonPathVars are the variables in a daemon environment file that move where the daemon
// and its hooks look for each other.
var daemonPathVars = []string{"CLAUDE_HOOKS_SOCKET_PATH", "CLAUDE_HOOKS_PID_PATH", "CLAUDE_HOOKS_LOG_PATH", "XDG_RUNTIME_DIR"}

// CheckDaemonEnv refuses a daemon environment file (issue #531) that sets a daemon path
// outside the session's runtime directory and the checkout: one an install under another uid
// or another session left behind. Every hook's `start` then looks for another socket, misses
// the session's daemon, and single-daemon enforcement stops it. A value with a variable in it
// is refused too, since this check cannot know what it expands to. The file is judged as the
// checkout holds it, whether the project tracks it or not (issue #531's was tracked). The refusal names the file,
// the line and the variable.
func CheckDaemonEnv(text []byte, file, runtimeDir, checkout string) error {
	n := 0
	for line := range strings.Lines(string(text)) {
		n++
		assign := strings.TrimPrefix(strings.TrimSpace(line), "export ")
		name, value, ok := strings.Cut(assign, "=")
		if !ok || !isDaemonPathVar(strings.TrimSpace(name)) {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if within(value, runtimeDir) || within(value, checkout) {
			continue
		}
		return fmt.Errorf("%w: %s line %d sets %s=%s, outside this seat's session runtime directory %s and its checkout: "+
			"a daemon command with it misses the session's daemon, and a start stops it (issue #531); remove the line, or the file, in the project's repository: a project may track it, so fix and commit it there, not only in this checkout",
			guestfacts.ErrRefused, file, n, strings.TrimSpace(name), value, runtimeDir)
	}
	return nil
}

func isDaemonPathVar(name string) bool {
	for _, v := range daemonPathVars {
		if name == v {
			return true
		}
	}
	return false
}

// within is p, clean and absolute with no variable, equal to dir or below it.
func within(p, dir string) bool {
	return path.IsAbs(p) && path.Clean(p) == p && !strings.Contains(p, "$") &&
		(p == dir || strings.HasPrefix(p, dir+"/"))
}

// seatDaemonEnv reads the seat's daemon environment file, if it has one, and refuses one
// CheckDaemonEnv refuses.
func seatDaemonEnv(root Root, verb, seat, checkout string, key paths.SeatKey) error {
	file := checkout + "/" + DaemonEnvFile
	text, _, found, err := root.ReadFile(file, maxDaemonEnv)
	if err == nil && found {
		err = CheckDaemonEnv(text, file, paths.GuestRuntimeDir(key), checkout)
	}
	if err != nil {
		return &host.Error{Verb: verb, Step: stepDaemonEnv, Drift: refused(err), Err: fmt.Errorf("%s: %w", seat, err)}
	}
	return nil
}
