package checkoutguards

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/host/lxc/unit"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/v1names"
)

// seatDoc is the LXC seat document, from src-go/internal/checkoutguards.
const seatDoc = "../../../" + v1names.LXCSeatDoc

// keyWord is the shell variable the documented maintenance command holds the seat key in.
const keyWord = "$k"

// daemonCommand marks the documented maintenance command: the one bash block that runs the
// checkout's hooks-daemon.
const daemonCommand = ".claude/hooks-daemon/bin/hooks-daemon"

// daemonPathVars are the overrides, besides XDG_RUNTIME_DIR, that decide where the hooks daemon
// puts its socket, PID file and log (the daemon's daemon/paths.py). The session and the
// maintenance shell must agree on each: both set it, or neither does. The host suffix of every
// runtime file name is the other input: the unit sets none, and the command's --clear-env and
// env -i (required below) keep the host's from reaching the guest, so both use the guest's own.
var daemonPathVars = []string{"CLAUDE_HOOKS_SOCKET_PATH", "CLAUDE_HOOKS_PID_PATH", "CLAUDE_HOOKS_LOG_PATH"}

// lxcSession is the session the document's command is held to.
func lxcSession(t *testing.T) unit.Session {
	t.Helper()
	u, err := paths.ParseGuestUser("agent1")
	if err != nil {
		t.Fatal(err)
	}
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return unit.Session{User: u, Group: "agents", Home: "/srv/agent1", Checkout: "/srv/agent1/src/repo.1", Team: team, Seat: 2}
}

// The class (issue #531): a session unit sets runtime environment that the documented
// maintenance shell lacks, so a daemon command run by hand for the seat computes other
// runtime paths than the session's daemon, and a `start` from there stops the session's
// daemon (single-daemon enforcement) or reports it NOT RUNNING. The detector holds the seat
// document's one hooks-daemon command to the unit Render writes: it clears the environment,
// sets every variable the unit's Environment= sets (a value that holds the seat key, with the
// key as $k), loads the unit's EnvironmentFile, and sets each daemon path variable exactly
// when the unit does.
func TestMaintenanceCommandHasTheSessionsEnvironment(t *testing.T) {
	s := lxcSession(t)
	text, err := unit.Render(s)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(seatDoc)
	if err != nil {
		t.Fatal(err)
	}
	block := maintenanceBlock(t, string(doc))
	key := paths.LXCSeatKey(s.Team, s.Checkout, s.Seat).String()
	unitVars := map[string]bool{}
	for _, pair := range strings.Fields(unitValue(t, text, "Environment=")) {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			t.Fatalf("the unit's Environment= holds %q, not NAME=value", pair)
		}
		unitVars[name] = true
		want := name + "="
		if strings.Contains(value, key) {
			want += strings.ReplaceAll(value, key, keyWord)
		}
		if !strings.Contains(block, want) {
			t.Errorf("the maintenance command does not set %s as the session unit does (want %q):\n%s", name, want, block)
		}
	}
	envFile := strings.ReplaceAll(unitValue(t, text, "EnvironmentFile="), key, keyWord)
	for _, want := range []string{"--clear-env", "env -i", "set -a", envFile} {
		if !strings.Contains(block, want) {
			t.Errorf("the maintenance command lacks %q, so its environment is not the session unit's:\n%s", want, block)
		}
	}
	for _, name := range daemonPathVars {
		if inDoc := strings.Contains(block, name+"="); inDoc != unitVars[name] {
			t.Errorf("%s: set by the session unit %v, by the maintenance command %v; they must agree", name, unitVars[name], inDoc)
		}
	}
}

// maintenanceBlock is the seat document's one fenced bash block that runs the hooks daemon,
// with its double quotes taken out so a quoted value compares as its words.
func maintenanceBlock(t *testing.T, doc string) string {
	t.Helper()
	var found []string
	for i, part := range strings.Split(doc, "```") {
		if i%2 == 1 && strings.HasPrefix(part, "bash\n") && strings.Contains(part, daemonCommand) {
			found = append(found, strings.ReplaceAll(part, `"`, ""))
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s has %d bash blocks that run %s, not one: it must show how to run a daemon command for a seat by hand", seatDoc, len(found), daemonCommand)
	}
	return found[0]
}

// unitValue is the value of the unit's one line that starts with prefix.
func unitValue(t *testing.T, text []byte, prefix string) string {
	t.Helper()
	var found []string
	for line := range strings.Lines(string(text)) {
		if v, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), prefix); ok {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		t.Fatalf("the unit has %d %s lines, not one:\n%s", len(found), prefix, text)
	}
	return found[0]
}
