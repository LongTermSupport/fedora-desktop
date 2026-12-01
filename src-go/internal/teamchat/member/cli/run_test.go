package cli

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const digest = "0123456789abcdef0123456789abcdef"

type world struct {
	out, err bytes.Buffer
}

func (w *world) run(digest string, args ...string) term.ExitCode {
	return Run(Env{Args: args, Stdin: strings.NewReader(""), Stdout: &w.out, Stderr: &w.err, Digest: digest})
}

func (w *world) lastError(t *testing.T) exits.Error {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(w.err.String(), "\n"), "\n")
	e, err := exits.Decode([]byte(lines[len(lines)-1]))
	if err != nil {
		t.Fatalf("stderr %q: %v", w.err.String(), err)
	}
	return e
}

func TestDashDashVersionIsTheBareDigest(t *testing.T) {
	var w world
	if w.run(digest, "--version") != term.ExitOK || w.out.String() != digest+"\n" || w.err.Len() != 0 {
		t.Errorf("stdout %q stderr %q", w.out.String(), w.err.String())
	}
}

func TestVersionIsARecord(t *testing.T) {
	var w world
	if w.run(digest, "version") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	if w.out.String() != `{"kind":"version","v":1,"digest":"`+digest+`","records":1}`+"\n" {
		t.Errorf("%q", w.out.String())
	}
}

// `help version` says what the digest names (Plan 00265 R57): the ccy image's source, which the
// host's build and the image's build both digest, so equal digests are equal teamchat sources.
func TestHelpOfVersionSaysWhatTheDigestNames(t *testing.T) {
	var w world
	if w.run(digest, "help", "version") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	if !strings.Contains(w.out.String(), "image-source-digest") {
		t.Errorf("help version does not say what the digest names: %q", w.out.String())
	}
}

// Both forms exit 1 without a built digest: a binary that cannot name its source is a bug.
func TestNoDigestIsInternal(t *testing.T) {
	for _, d := range []string{"", "not-a-digest"} {
		for _, args := range [][]string{{"--version"}, {"version"}} {
			var w world
			if w.run(d, args...) != term.ExitFailure || w.out.Len() != 0 {
				t.Errorf("%q %q: stdout %q", d, args, w.out.String())
			}
			if e := w.lastError(t); e.Code != exits.CodeInternal {
				t.Errorf("%+v", e)
			}
		}
	}
}

func TestAnUnbuiltVerbNamesItsSlice(t *testing.T) {
	for _, c := range []struct {
		args []string
		msg  string
	}{
		{[]string{"questions"}, "teamchat questions is not wired into this binary; tell a human"},
		{[]string{"hook", "stop"}, "teamchat hook is not wired into this binary; tell a human"},
		{[]string{"status-line"}, "teamchat status-line is not wired into this binary; tell a human"},
		{[]string{"recv"}, "teamchat recv is not wired into this binary; tell a human"},
		{[]string{"run", "--plain", "--kind", "other", "--", "bash"}, "teamchat run is not wired into this binary; tell a human"},
	} {
		var w world
		if w.run(digest, c.args...) != term.ExitFailure || w.out.Len() != 0 {
			t.Errorf("%q: stdout %q", c.args, w.out.String())
		}
		e := w.lastError(t)
		if e.Code != exits.CodeInternal || e.Message != c.msg {
			t.Errorf("%q: %+v", c.args, e)
		}
	}
	var w world
	w.run(digest, "recv", "--team", "alpha")
	if e := w.lastError(t); e.Team == nil || e.Team.String() != "alpha" {
		t.Errorf("the team was not carried: %+v", e)
	}
}

// n3c-D5: a verb the binary passes in Env.Verbs runs, given the Env and its parsed line; a
// verb it does not pass is still unbuilt, and version and help stay cli's own.
func TestEnvVerbsRunsTheVerbsTheBinaryPasses(t *testing.T) {
	var got Invocation
	var gotEnv Env
	recv := func(e Env, inv Invocation) term.ExitCode {
		got, gotEnv = inv, e
		return exits.ExitTimedOut
	}
	version := func(Env, Invocation) term.ExitCode { return exits.ExitBusy }
	var out, errOut strings.Builder
	e := Env{
		Args: []string{"recv", "--team", "alpha"}, Stdout: &out, Stderr: &errOut, Digest: digest,
		Getenv: func(string) string { return "set" },
		Verbs:  map[string]RunFunc{"recv": recv, "version": version},
	}
	if code := Run(e); code != exits.ExitTimedOut {
		t.Fatalf("recv: exit %d, stderr %q", code, errOut.String())
	}
	if got.Verb.Name != "recv" || got.Team == nil || got.Team.String() != "alpha" || gotEnv.Getenv("X") != "set" {
		t.Fatalf("recv was given %+v", got)
	}
	e.Args = []string{"version"}
	if code := Run(e); code != term.ExitOK {
		t.Fatalf("version: exit %d, not cli's own", code)
	}
	e.Args = []string{"questions"}
	if code := Run(e); code != term.ExitFailure || !strings.Contains(errOut.String(), "teamchat questions is not wired") {
		t.Fatalf("questions: exit %d, stderr %q", code, errOut.String())
	}
	errOut.Reset()
	e.Args = []string{"wait"}
	if code := Run(e); code != term.ExitFailure || !strings.Contains(errOut.String(), "teamchat wait is not wired into this binary") {
		t.Fatalf("wait: exit %d, stderr %q", code, errOut.String())
	}
}

func TestAUsageErrorIs64(t *testing.T) {
	var w world
	if w.run(digest, "--team", "alpha", "recv") != term.ExitUsage {
		t.Error("not 64")
	}
	if e := w.lastError(t); e.Code != exits.CodeUsage {
		t.Errorf("%+v", e)
	}
}

func TestHelpListsEveryVerb(t *testing.T) {
	var w world
	if w.run(digest, "help") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	for _, v := range Verbs() {
		if !strings.Contains(w.out.String(), Usage(v)+"\n") {
			t.Errorf("help does not show %q", Usage(v))
		}
	}
	if !strings.Contains(w.out.String(), "teamchat help exit-codes") {
		t.Error("help does not point at the exit codes")
	}
}

func TestHelpOfOneVerb(t *testing.T) {
	for _, args := range [][]string{{"help", "reply"}, {"help", "seat", "set-aside"}} {
		var w world
		if w.run(digest, args...) != term.ExitOK {
			t.Fatal(w.err.String())
		}
		v, ok := lookup(strings.Join(args[1:], " "))
		if !ok || !strings.HasPrefix(w.out.String(), Usage(v)+"\n") || !strings.Contains(w.out.String(), v.Does) {
			t.Errorf("%q: %q", args, w.out.String())
		}
	}
}

// fedora-desktop#421: help ping and help reply list the closed verbs each takes, and for each
// verb whether it needs, may take or takes no reference, and the forms it takes, all read from
// the protocol's verb table so help cannot drift from what a send accepts.
func TestHelpOfPingAndReplyListsTheVerbsAndTheirReferences(t *testing.T) {
	for verb, answer := range map[string]bool{"ping": false, "reply": true} {
		var w world
		if w.run(digest, "help", verb) != term.ExitOK {
			t.Fatal(w.err.String())
		}
		listed := 0
		for name, rule := range proto.Verbs {
			if proto.IsAnswerVerb(name) == answer && name != proto.VerbCheck {
				listed++
				helpSaysVerbRef(t, verb, w.out.String(), name, rule)
			}
		}
		if listed == 0 {
			t.Errorf("help %s listed no verb", verb)
		}
	}
	var w world
	if w.run(digest, "help", "ping") != term.ExitOK || strings.Contains(w.out.String(), "      check: ") {
		t.Errorf("help ping lists the probe's check:\n%s", w.out.String())
	}
}

// helpSaysVerbRef checks help's line for name: its need of a reference and each form it takes.
func helpSaysVerbRef(t *testing.T, verb, help, name string, rule proto.VerbRule) {
	t.Helper()
	needWords := map[proto.Need]string{proto.Required: "needs", proto.Optional: "may take", proto.Forbidden: "takes no"}
	lines := strings.Split(help, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "      "+name+": ") })
	if i < 0 {
		t.Errorf("help %s does not list %s:\n%s", verb, name, help)
		return
	}
	if !strings.Contains(lines[i], needWords[rule.Ref]) {
		t.Errorf("help %s: %q does not say %q", verb, lines[i], needWords[rule.Ref])
	}
	for _, form := range rule.RefForms() {
		if !strings.Contains(lines[i], proto.RefSpellings[form]) {
			t.Errorf("help %s: %q does not name the form %s", verb, lines[i], form)
		}
	}
}

// Plan 00265 R7: a human's post with no question number is answered with reply, which posts in
// that post's thread; help thread and help reply both say so, since thread takes only Q<n>.
func TestHelpSaysAHumansUnnumberedPostIsAnsweredWithReply(t *testing.T) {
	for _, verb := range []string{"thread", "reply"} {
		var w world
		if w.run(digest, "help", verb) != term.ExitOK {
			t.Fatal(w.err.String())
		}
		if !strings.Contains(w.out.String(), "a human's post with no Q<n>: teamchat reply '<id>' answers it in its own thread") {
			t.Errorf("help %s does not say how a human's unnumbered post is answered:\n%s", verb, w.out.String())
		}
	}
}

func TestHelpOfNoSuchVerbIs64(t *testing.T) {
	for _, args := range [][]string{{"help", "nonsense"}, {"help", "seat"}, {"help", "recv", "x"}} {
		var w world
		if w.run(digest, args...) != term.ExitUsage {
			t.Errorf("%q: not 64", args)
		}
	}
}

// CL4: help exit-codes prints the table from the same data.
func TestHelpExitCodesIsTheTable(t *testing.T) {
	var w world
	if w.run(digest, "help", "exit-codes") != term.ExitOK {
		t.Fatal(w.err.String())
	}
	for _, r := range exits.Table() {
		line := helpExitLine(r)
		if !strings.Contains(w.out.String(), line+"\n") {
			t.Errorf("no line %q", line)
		}
	}
	for _, c := range exits.Classes {
		if !strings.Contains(w.out.String(), c.Does()) {
			t.Errorf("class %s not shown", c)
		}
	}
	// n3d-D11: the forge's own rate limit and its silence are listed.
	for _, code := range []string{exits.CodeForgeRate, exits.CodeForgeDown} {
		if !strings.Contains(w.out.String(), code) {
			t.Errorf("code %s not shown", code)
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestAFailedStdoutIsInternal(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"help", "recv"}, {"help", "exit-codes"}, {"version"}, {"--version"}} {
		var errOut bytes.Buffer
		if Run(Env{Args: args, Stdout: failWriter{}, Stderr: &errOut, Digest: digest}) != term.ExitFailure {
			t.Errorf("%q: not internal", args)
		}
	}
}
