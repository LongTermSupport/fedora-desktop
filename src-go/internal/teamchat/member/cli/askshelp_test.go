package cli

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

// helpEnv is an Env whose every outside verb fails the test if it runs.
func helpEnv(t *testing.T, args []string, out, errOut *bytes.Buffer) Env {
	t.Helper()
	verbs := map[string]RunFunc{}
	for _, name := range outside {
		verbs[name] = func(Env, Invocation) term.ExitCode {
			t.Errorf("%q ran %s", args, name)
			return term.ExitFailure
		}
	}
	return Env{
		Args: args, Stdin: noStdin{t}, Stdout: out, Stderr: errOut, Digest: digest, Verbs: verbs,
		Getenv: func(string) string { t.Errorf("%q read the environment", args); return "" },
	}
}

// The help detector's class (internal/helpcheck): every verb with --help or -h prints its own
// help, the same as `teamchat help <verb>`, on stdout and exits 0, running nothing.
func TestEveryVerbAnswersAskingForHelp(t *testing.T) {
	verbs := HelpVerbs()
	if len(verbs) != len(table) {
		t.Fatalf("HelpVerbs lists %d verbs, the table has %d", len(verbs), len(table))
	}
	for _, words := range verbs {
		for _, flag := range []string{"--help", "-h"} {
			args := append(slices.Clone(words), flag)
			var out, errOut bytes.Buffer
			if code := Run(helpEnv(t, args, &out, &errOut)); code != term.ExitOK {
				t.Errorf("%q: exit %d, stderr %q", args, code, errOut.String())
				continue
			}
			v, ok := lookup(strings.Join(words, " "))
			if !ok || out.String() != helpVerb(v) || errOut.Len() != 0 {
				t.Errorf("%q: stdout %q stderr %q", args, out.String(), errOut.String())
			}
			if !strings.Contains(out.String(), words[len(words)-1]) {
				t.Errorf("%q: the help does not name the verb", args)
			}
		}
	}
}

// teamchat --help (or -h) alone is teamchat help, and help comes before a flag's other checks.
func TestTheCommandAnswersAskingForHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--team", "alpha", "--help"}} {
		var out, errOut bytes.Buffer
		if code := Run(helpEnv(t, args, &out, &errOut)); code != term.ExitOK || out.String() != helpAll() || errOut.Len() != 0 {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, out.String(), errOut.String())
		}
	}
	args := []string{"recv", "--team", "A", "--colour", "--help"}
	var out, errOut bytes.Buffer
	if code := Run(helpEnv(t, args, &out, &errOut)); code != term.ExitOK || !strings.HasPrefix(out.String(), "teamchat recv") {
		t.Errorf("%q: exit %d stdout %q stderr %q", args, code, out.String(), errOut.String())
	}
}

// A --help after "--" is the launched command's, not teamchat's: run reads it as its CMD.
func TestAHelpAfterTheSeparatorIsTheCommands(t *testing.T) {
	args := []string{"run", "--plain", "--kind", "other", "--", "bash", "--help"}
	var out, errOut bytes.Buffer
	if code := Run(Env{Args: args, Stdout: &out, Stderr: &errOut, Digest: digest}); code != term.ExitFailure ||
		!strings.Contains(errOut.String(), "teamchat run is not wired") {
		t.Errorf("exit %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}
