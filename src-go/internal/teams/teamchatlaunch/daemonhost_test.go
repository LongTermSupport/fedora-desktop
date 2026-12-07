package teamchatlaunch

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// testMachine is the fake machine's hostname, and testSeatHost the variable a host seat on it
// is given: the short name and the host suffix.
const (
	testMachine  = "box.example.test"
	testSeatHost = "HOOKS_DAEMON_HOSTNAME=box-host"
)

// A host seat's session carries a hooks daemon hostname of its own, made from the machine's short
// name, so a persistent cron scoped to the machine's name (which a ccy container on it reports
// as its CCY_HOST_HOSTNAME) does not bind the host seat too.
func TestCCRunOnTeamchatNamesTheHostSeatForTheHooksDaemon(t *testing.T) {
	for name, machine := range map[string]string{"short": "box", "fqdn": "box.example.test"} {
		t.Run(name, func(t *testing.T) {
			w := newCC(t)
			w.pool("repo.1+site.host")
			w.verbs.Hostname = func() (string, error) { return machine, nil }
			if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK {
				t.Fatalf("exit %d: %s", code, w.err)
			}
			if !slices.Contains(w.fg.cmds[0].Env, testSeatHost) {
				t.Fatalf("env %q", w.fg.cmds[0].Env)
			}
		})
	}
}

// A hooks daemon hostname the person exported is theirs: nothing is added, so the session
// inherits it unchanged. One that is only blanks names nothing (the daemon strips it).
func TestCCRunKeepsTheHooksDaemonHostnameThePersonSet(t *testing.T) {
	for own, want := range map[string]bool{"my-role": false, "  ": true} {
		w := newCC(t)
		w.pool("repo.1+site.host")
		getenv := w.verbs.Getenv
		w.verbs.Getenv = func(k string) string {
			if k == EnvDaemonHostname {
				return own
			}
			return getenv(k)
		}
		if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK {
			t.Fatalf("%q: exit %d: %s", own, code, w.err)
		}
		added := slices.ContainsFunc(w.fg.cmds[0].Env, func(kv string) bool { return strings.HasPrefix(kv, EnvDaemonHostname+"=") })
		if got := slices.Contains(w.fg.cmds[0].Env, testSeatHost); got != want || added != want {
			t.Errorf("%q: env %q", own, w.fg.cmds[0].Env)
		}
	}
}

// A hostname that cannot be read, or that is not one DNS label before its first dot, stops the
// launch before any seat is taken: a seat with the machine's own name would bind the
// machine-scoped crons again, silently.
func TestCCRunRefusesAHostnameItCannotUse(t *testing.T) {
	for name, c := range map[string]struct {
		host string
		err  error
	}{
		"unreadable": {err: errors.New("uname failed")},
		"empty":      {host: ""},
		"dot first":  {host: ".example.test"},
		"not dns":    {host: "box_1"},
		"hyphen end": {host: "box-"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCC(t)
			w.pool("repo.1+site.host")
			w.verbs.Hostname = func() (string, error) { return c.host, c.err }
			if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitFailure {
				t.Fatalf("exit %d: %s", code, w.err)
			}
			if w.taker.took != nil || len(w.fg.cmds) != 0 || !strings.Contains(w.err.String(), EnvDaemonHostname) {
				t.Errorf("took %+v, started %v, said %q", w.taker.took, w.fg.cmds, w.err)
			}
		})
	}
}

// The agent-bus (v1) launch is the frozen bash's, byte for byte, and gets no hostname: on v1
// HOOKS_DAEMON_HOSTNAME is the install's bus role (pingbus suggest-handle reads it). cc-run
// refuses a v1 list since the deactivation, so this holds the dormant ccRunV1 until it is deleted.
func TestCCRunOnAgentBusAddsNoHooksDaemonHostname(t *testing.T) {
	w := newCC(t)
	w.verbs.Hostname = func() (string, error) { t.Error("the v1 launch read the hostname"); return testMachine, nil }
	if code := w.dormantV1("cc-s1", "4242", "1@v1team", "false"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	for _, e := range w.exec.Execs() {
		if slices.ContainsFunc(e.Env, func(kv string) bool { return strings.HasPrefix(kv, EnvDaemonHostname+"=") }) {
			t.Errorf("env %q", e.Env)
		}
	}
}
