package admin

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// noStdin fails any read: a verb asked for help never reads its stdin.
type noStdin struct{ t *testing.T }

func (r noStdin) Read([]byte) (int, error) {
	r.t.Error("stdin was read")
	return 0, errors.New("no stdin")
}

// helpRun is a run asked for help, with the accounts its class check looked up.
type helpRun struct {
	outcome
	looked []string
}

// askHelp runs args as an owner whose account lookup fails, so a class check that ran would
// show in looked and fail the run.
func askHelp(t *testing.T, args []string) helpRun {
	t.Helper()
	proc := ownerProc()
	proc.lookupErr = errors.New("the class was checked")
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), Env{Args: args, Stdin: noStdin{t}, Stdout: &stdout, Stderr: &stderr, Proc: proc, Digest: digest})
	return helpRun{outcome{code, stdout.String(), stderr.String()}, proc.looked}
}

// The help detector's class (internal/helpcheck): every verb with --help or -h prints its
// usage on stdout and exits 0, before the caller class is checked and before anything is read.
func TestEveryVerbAnswersAskingForHelp(t *testing.T) {
	verbs := HelpVerbs()
	if len(verbs) != len(verbTable) {
		t.Fatalf("HelpVerbs lists %d verbs, the table has %d", len(verbs), len(verbTable))
	}
	for _, words := range verbs {
		for _, flag := range []string{"--help", "-h"} {
			args := append(slices.Clone(words), flag)
			got := askHelp(t, args)
			name := strings.Join(words, " ")
			if got.code != term.ExitOK || got.stderr != "" || len(got.looked) != 0 ||
				!strings.HasPrefix(got.stdout, "usage: teamchat-admin "+name+" ") {
				t.Errorf("%q: %+v", args, got)
			}
		}
	}
}

// A verb with its own help text answers with it, whatever other flags the line holds.
func TestAVerbsOwnHelpIsItsAnswer(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"team", "rotate-ca", "--help"}, rotateHelp()},
		{[]string{"restore-drill", "--help", "--clean"}, drillHelp},
	} {
		if got := askHelp(t, c.args); got.code != term.ExitOK || got.stdout != c.want {
			t.Errorf("%q: %+v", c.args, got)
		}
	}
}

// teamchat-admin --help, or a line naming no whole verb, is the usage on stdout, exit 0.
func TestTheCommandAnswersAskingForHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"team", "--help"}, {"frobnicate", "-h"}} {
		got := askHelp(t, args)
		if got.code != term.ExitOK || got.stderr != "" || len(got.looked) != 0 ||
			!strings.HasPrefix(got.stdout, "usage: teamchat-admin <verb> [flags]\n") || !strings.Contains(got.stdout, "  team apply\n") {
			t.Errorf("%q: %+v", args, got)
		}
	}
}
