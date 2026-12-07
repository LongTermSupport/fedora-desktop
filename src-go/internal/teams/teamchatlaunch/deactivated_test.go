package teamchatlaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// deactivatedWords are what every refusal of a v1 launch says: that v1 is off, the teamchat route
// and the take-down that still works.
var deactivatedWords = []string{"agent-bus (v1) teams are deactivated", "which ccy-teams create makes", "ccy-teams remove"}

func saysDeactivated(t *testing.T, name, stderr string) {
	t.Helper()
	for _, want := range deactivatedWords {
		if !strings.Contains(stderr, want) {
			t.Errorf("%s: stderr lacks %q:\n%s", name, want, stderr)
		}
	}
}

// Plan 00282, the v1 deactivation: each launch verb refuses a list on agent-bus with 78 before it
// writes a membership, prints a mount or runs agent-bus; a launch-args on no team, which carried
// the v1 kit idle, is refused the same way (the launcher no longer asks it).
func TestEveryLaunchVerbRefusesAnAgentBusList(t *testing.T) {
	w := newVerbs(t)
	for name, args := range map[string][]string{
		"launch-args":             {"launch-args", "s1", w.checkout, "1@v1team", "", "--"},
		"launch-args, no team":    {"launch-args", "s1", w.checkout, "", "", "--"},
		"seat-check":              {"seat-check", "1@v1team", "--resolved"},
		"seat-check, team alone":  {"seat-check", "v1team"},
		"seat-take":               {"seat-take", "1@v1team", "--no-prompt"},
		"a name no system places": {"seat-check", "1@v1team,2@v1team"},
	} {
		w.initArgs = nil
		code := w.run(args...)
		if code != term.ExitConfig || w.out.Len() != 0 || w.initArgs != nil || len(w.exec.Execs()) != 0 {
			t.Errorf("%s: exit %d, out %q, membership %q, ran %+v", name, code, w.out, w.initArgs, w.exec.Execs())
		}
		saysDeactivated(t, name, w.err.String())
	}
}

// A list that is not a list is said as such (64), never as the deactivation.
func TestAMalformedListIsAUsageErrorNotTheDeactivation(t *testing.T) {
	w := newVerbs(t)
	for _, args := range [][]string{
		{"seat-check", " 1@v1team , X!"},
		{"seat-take", "1@v1team,,2@v1team"},
		{"seat-check", ""},
		{"launch-args", "s1", w.checkout, "1@x!", "", "--"},
	} {
		code := w.run(args...)
		if code != term.ExitUsage || strings.Contains(w.err.String(), "deactivated") || len(w.exec.Execs()) != 0 {
			t.Errorf("%q: exit %d: %s", args, code, w.err)
		}
	}
}

// Host cc on a v1 list, and `cc --bus` (no list), are refused with 78 before the session's
// settings are written or anything runs.
func TestCCRunRefusesAnAgentBusListAndTheBareBus(t *testing.T) {
	for name, c := range map[string]struct{ seats, bus string }{
		"a v1 team": {"1@v1team", "false"},
		"cc --bus":  {"", "true"},
	} {
		w := newCC(t)
		code := w.ccRun("cc-s1", c.seats, c.bus)
		if code != term.ExitConfig || len(w.exec.Execs()) != 0 || len(w.fg.cmds) != 0 || len(w.taker.took) != 0 {
			t.Errorf("%s: exit %d, ran %+v %+v", name, code, w.exec.Execs(), w.fg.cmds)
		}
		if _, err := os.Stat(filepath.Join(w.tmp, "settings.json")); !os.IsNotExist(err) {
			t.Errorf("%s: the session's settings were written (%v)", name, err)
		}
		saysDeactivated(t, name, w.err.String())
	}
	w := newCC(t)
	if code := w.ccRun("cc-s1", "1@x!", "false"); code != term.ExitUsage || strings.Contains(w.err.String(), "deactivated") {
		t.Errorf("a malformed list: exit %d: %s", code, w.err)
	}
}
