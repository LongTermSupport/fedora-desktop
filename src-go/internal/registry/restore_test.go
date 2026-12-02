package registry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fifotest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/screen"
)

func joinArgs(args []string) string { return strings.Join(args, "|") }

// conversation is a Claude session id, as the SessionStart hook records it.
const conversation = "0f1e2d3c-4b5a-4968-8776-655443322110"

// Plan 00203 SPEC-team-add-and-restart C5: the recorded set, ccy's compose and supervise flags,
// every recorded conversation selector removed from either side of `--`, and one
// `--resume <id>`; never --continue.
func TestResumeArgsGoldenCases(t *testing.T) {
	const r = "--resume|" + conversation
	cases := []struct {
		name    string
		compose string
		prefix  string
		args    []string
		want    string
	}{
		{"ccy appends supervise and the resume", "", "ccy", []string{"--token", "work"}, "--token|work|--supervise|" + r},
		{"supervise not doubled", "", "ccy", []string{"--supervise", "--token", "work"}, "--supervise|--token|work|" + r},
		{"no-supervise respected", "", "ccy", []string{"--no-supervise"}, "--no-supervise|" + r},
		{"a recorded continue goes", "", "ccy", []string{"--continue"}, "--supervise|" + r},
		{"a short continue goes", "", "ccy", []string{"-c"}, "--supervise|" + r},
		{"a recorded resume goes with its value", "", "ccy", []string{"--resume", "abc", "--no-ssh"}, "--no-ssh|--supervise|" + r},
		{"a short resume goes with its value", "", "ccy", []string{"-r", "abc"}, "--supervise|" + r},
		{"a resume with an equals sign goes", "", "ccy", []string{"--resume=abc"}, "--supervise|" + r},
		{"a bare resume keeps the next flag", "", "ccy", []string{"--resume", "--no-ssh"}, "--no-ssh|--supervise|" + r},
		{"a session id goes with its value", "", "ccy", []string{"--", "--session-id", "x", "--session-id=y", "--model", "opus"}, "--supervise|--|--model|opus|" + r},
		{"a ccy flag's value is not a selector", "", "ccy", []string{"--token", "-c"}, "--token|-c|--supervise|" + r},
		{"after dash dash every selector is claude's", "", "ccy", []string{"--token", "t", "--", "--model", "opus", "--continue"}, "--token|t|--supervise|--|--model|opus|" + r},
		{"supervise after dash dash is claude's", "", "ccy", []string{"--", "--supervise"}, "--supervise|--|--supervise|" + r},
		{"cc gets the resume only", "", "cc", []string{"--model", "opus", "-c"}, "--model|opus|" + r},
		{"cc has no ccy flags", "", "cc", []string{"--token", "-c"}, "--token|" + r},
		{"empty in", "", "ccy", nil, "--supervise|" + r},
		{"compose started", "started", "ccy", []string{"--token", "t"}, "--token|t|--compose|start|--supervise|" + r},
		{"compose running", "running", "ccy", nil, "--compose|start|--supervise|" + r},
		{"compose declined", "declined", "ccy", []string{"--"}, "--compose|skip|--supervise|--|" + r},
		{"compose is ccy's flag only", "started", "cc", []string{"-x"}, "-x|" + r},
	}
	shipped := shippedCheckout(t)
	for _, c := range cases {
		got, err := ResumeArgs(c.compose, c.prefix, shipped, c.args, conversation)
		if err != nil || joinArgs(got) != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, joinArgs(got), err, c.want)
		}
		if slices.Contains(got, "--continue") {
			t.Errorf("%s: --continue in %q", c.name, joinArgs(got))
		}
		if c.prefix == "ccy" && ResumeID(got) != conversation {
			t.Errorf("%s: ResumeID of %q is %q", c.name, joinArgs(got), ResumeID(got))
		}
	}
}

// Plan 00135 Phase 13: a record marked to start fresh with no conversation recorded is started
// with the arguments a resume would get, less the resume: no selector at all, never --continue.
func TestFreshArgsAreTheResumeArgsWithoutTheResume(t *testing.T) {
	cases := []struct {
		name, compose, prefix string
		args                  []string
		want                  string
	}{
		{"ccy gets supervise", "", "ccy", []string{"--token", "work"}, "--token|work|--supervise"},
		{"a recorded continue goes", "", "ccy", []string{"--continue", "-r", "abc"}, "--supervise"},
		{"compose replayed", "declined", "ccy", []string{"--", "--model", "opus", "-c"}, "--compose|skip|--supervise|--|--model|opus"},
		{"cc gets its own words only", "started", "cc", []string{"--bus", "--resume"}, "--bus"},
	}
	shipped := shippedCheckout(t)
	for _, c := range cases {
		got, err := FreshArgs(c.compose, c.prefix, shipped, c.args)
		if err != nil || joinArgs(got) != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, joinArgs(got), err, c.want)
		}
	}
	if _, err := FreshArgs("maybe", "ccy", shipped, nil); err == nil {
		t.Fatal("a bad compose outcome is an error")
	}
}

// Issue 417: a plain `ccy --teams` resumes the seats' recorded conversation, so a fresh start of a
// seated ccy record says --fresh, before any `--`; a resume never does, and cc has no --fresh.
func TestFreshArgsOfASeatedCcyRecordSayFresh(t *testing.T) {
	cases := []struct {
		name, prefix string
		args         []string
		want         string
	}{
		{"seated ccy", "ccy", []string{"--teams", "1@alpha"}, "--teams|1@alpha|--supervise|--fresh"},
		{"seated with equals", "ccy", []string{"--teams=1@alpha", "--", "--model", "opus"}, "--teams=1@alpha|--supervise|--fresh|--|--model|opus"},
		{"teams after dash dash is claude's", "ccy", []string{"--", "--teams", "x"}, "--supervise|--|--teams|x"},
		{"a token value is not teams", "ccy", []string{"--token", "--teams"}, "--token|--teams|--supervise"},
		{"cc is never told", "cc", []string{"--teams", "1@alpha"}, "--teams|1@alpha"},
	}
	shipped := shippedCheckout(t)
	for _, c := range cases {
		got, err := FreshArgs("", c.prefix, shipped, c.args)
		if err != nil || joinArgs(got) != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, joinArgs(got), err, c.want)
		}
	}
	got, err := ResumeArgs("", "ccy", shipped, []string{"--teams", "1@alpha", "--fresh", "--rebind"}, conversation)
	if err != nil || joinArgs(got) != "--teams|1@alpha|--supervise|--resume|"+conversation {
		t.Errorf("a resume drops a recorded --fresh and --rebind and adds none: got %q, %v", joinArgs(got), err)
	}
}

// --fresh and --rebind decide one launch's conversation: a restore never replays them.
func TestFreshAndRebindAreNotReplayed(t *testing.T) {
	for _, w := range []string{"--fresh", "--rebind"} {
		if FlagClass(w) != ClassDrop {
			t.Errorf("%s is %s, want drop", w, FlagClass(w))
		}
		if out := strings.TrimSpace(bashWithArgs(t, `ccy_registry_flag_class "$1"`, w)); out != string(ClassDrop) {
			t.Errorf("%s: bash says %q", w, out)
		}
	}
}

// Selectors is the one reading of claude's conversation selectors a seat launch decides on.
func TestSelectorsOfClaudesArguments(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want Selection
	}{
		{"none", []string{"--model", "opus"}, Selection{}},
		{"continue", []string{"--continue"}, Selection{Continue: true}},
		{"short continue", []string{"-c"}, Selection{Continue: true}},
		{"picker", []string{"--resume"}, Selection{Picker: true}},
		{"picker before a flag", []string{"-r", "--model", "opus"}, Selection{Picker: true}},
		{"resume id", []string{"--resume", conversation}, Selection{Resume: conversation}},
		{"short resume id", []string{"-r", conversation}, Selection{Resume: conversation}},
		{"resume equals", []string{"--resume=" + conversation}, Selection{Resume: conversation}},
		{"session id", []string{"--session-id", conversation}, Selection{SessionID: conversation}},
		{"session id equals", []string{"--session-id=" + conversation}, Selection{SessionID: conversation}},
	}
	for _, c := range cases {
		if got := Selectors(c.args); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	if got := Selectors([]string{"--continue", "--resume", conversation}); got.Count() != 2 {
		t.Errorf("two selectors counted %d", got.Count())
	}
	if got := Selectors(nil); got.Count() != 0 {
		t.Errorf("no selector counted %d", got.Count())
	}
	if _, err := FreshArgs("", "", t.TempDir(), nil); err == nil {
		t.Fatal("an empty prefix is an error")
	}
}

func TestResumeArgsErrors(t *testing.T) {
	shipped := shippedCheckout(t)
	if _, err := ResumeArgs("maybe", "ccy", shipped, nil, conversation); err == nil || err.Error() != "compose outcome 'maybe' is not one of started declined running" {
		t.Fatalf("got %v", err)
	}
	if _, err := ResumeArgs("", "", shipped, nil, conversation); err == nil {
		t.Fatal("an empty prefix is an error")
	}
	for _, id := range []string{"", "abc", "--continue", conversation + "x", "0f1e2d3c-4b5a-4968-8776-65544332211g"} {
		if _, err := ResumeArgs("", "ccy", shipped, nil, id); err == nil || !strings.Contains(err.Error(), "not a Claude session id") {
			t.Errorf("%q: got %v", id, err)
		}
	}
}

// shippedCheckout is a checkout that ships the hooks daemon's supervisor.
func shippedCheckout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	supervisor := filepath.Join(dir, SupervisorPath)
	if err := os.MkdirAll(filepath.Dir(supervisor), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(supervisor, []byte("# the supervisor\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Issue lts-agentic-ccy#63: a restore defaults a ccy session to --supervise only where its
// checkout ships the supervisor (the hooks daemon deploys it); without one ccy runs the session
// unsupervised, as a launch with neither flag does. A recorded choice is replayed either way.
func TestASuperviseDefaultOnlyWhereTheCheckoutShipsTheSupervisor(t *testing.T) {
	bare := t.TempDir()
	cases := []struct {
		name string
		dir  string
		args []string
		want string
	}{
		{"shipped gets the default", shippedCheckout(t), []string{"--token", "work"}, "--token|work|--supervise"},
		{"none shipped gets no default", bare, []string{"--token", "work"}, "--token|work"},
		{"a recorded supervise is kept", bare, []string{"--supervise"}, "--supervise"},
		{"a recorded no-supervise is kept", bare, []string{"--no-supervise"}, "--no-supervise"},
		{"a supervisor that is a directory is none", dirAsSupervisor(t), nil, ""},
	}
	for _, c := range cases {
		got, err := FreshArgs("", "ccy", c.dir, c.args)
		if err != nil || joinArgs(got) != c.want {
			t.Errorf("fresh, %s: got %q, %v; want %q", c.name, joinArgs(got), err, c.want)
		}
		got, err = ResumeArgs("", "ccy", c.dir, c.args, conversation)
		want := strings.TrimPrefix(c.want+"|--resume|"+conversation, "|")
		if err != nil || joinArgs(got) != want {
			t.Errorf("resume, %s: got %q, %v; want %q", c.name, joinArgs(got), err, want)
		}
	}
	if _, err := FreshArgs("", "ccy", "", nil); err == nil || !strings.Contains(err.Error(), "no checkout") {
		t.Errorf("a ccy record with no checkout: got %v", err)
	}
	got, err := FreshArgs("", "cc", "", []string{"--model", "opus"})
	if err != nil || joinArgs(got) != "--model|opus" {
		t.Errorf("cc is never asked about a supervisor: got %q, %v", joinArgs(got), err)
	}
}

// A checkout whose supervisor cannot be looked at is an error, never taken as one without it.
func TestAnUnreadableCheckoutIsAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory whatever its mode")
	}
	dir := t.TempDir()
	ccy := filepath.Join(dir, ".claude")
	if err := os.Mkdir(ccy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ccy, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(ccy, 0o700); err != nil {
			t.Error(err)
		}
	})
	if _, err := FreshArgs("", "ccy", dir, nil); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("got %v", err)
	}
}

// dirAsSupervisor is a checkout whose supervisor's path is a directory.
func dirAsSupervisor(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, SupervisorPath), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSessionIDIsAUUID(t *testing.T) {
	if !SessionID(conversation) || !SessionID(strings.ToUpper(conversation)) || SessionID("d2dae64d") {
		t.Fatal("SessionID")
	}
}

func TestFlagClassAgreesWithBash(t *testing.T) {
	words := []string{
		"--rebuild", "--rebuild=1", "--update-token=x", "--update-token", "--teams=1@a", "--teams", "--token", "--no-ssh",
		"--supervise", "--compose", "--no-restore", "-h", "--model", "plain", "--connect", "--engine", "--until",
		"--no-bus",
	}
	if FlagClass("--no-bus") != ClassKeep {
		t.Errorf("--no-bus is replayed: a restore keeps a session out of the bus as it was launched")
	}
	for _, w := range words {
		out := strings.TrimSpace(bashWithArgs(t, `ccy_registry_flag_class "$1"`, w))
		if got := FlagClass(w); string(got) != out {
			t.Errorf("%s: bash %q, go %q", w, out, got)
		}
	}
}

func TestResumeIDAndSupervisedGolden(t *testing.T) {
	idCases := []struct {
		args []string
		want string
	}{
		{[]string{"--token", "work", "--supervise", "--continue"}, ""},
		{[]string{"--token", "work", "--", "--resume", "0a1b-2c"}, "0a1b-2c"},
		{[]string{"--resume=0a1b"}, "0a1b"},
		{[]string{"--supervise", "-r", "0a1b"}, "0a1b"},
		{[]string{"--token", "-r", "--continue"}, ""},
		{[]string{"--resume"}, ""},
		{[]string{"--resume", "a", "--resume=b"}, "b"},
		{[]string{"--", "--token", "-r", "x"}, "x"},
		{[]string{"--model", "-r", "x"}, "x"},
		// A bare --resume opens the picker: the flag after it is not its id (fedora-desktop#411).
		{[]string{"--resume", "--teams", "x"}, ""},
		{[]string{"-r", "--no-ssh"}, ""},
		{[]string{"--", "--resume", "--model", "opus"}, ""},
		{[]string{"--resume", "--token", "-r", "x"}, ""},
		{[]string{"--resume", "--teams", "x", "-r", "0a1b"}, "0a1b"},
		{[]string{"--resume", "a", "--resume="}, ""},
		{[]string{"--session-id", "-r", "--continue"}, ""},
		{[]string{"-r", "a", "--continue"}, "a"},
	}
	for _, c := range idCases {
		if got := ResumeID(c.args); got != c.want {
			t.Errorf("%v: got %q, want %q", c.args, got, c.want)
		}
		out := strings.TrimSpace(bashWithArgs(t, `ccy_registry_resume_id "$@"`, c.args...))
		if out != c.want {
			t.Errorf("%v: bash %q, want %q", c.args, out, c.want)
		}
	}
	opencodeCases := []struct {
		prefix string
		args   []string
		want   bool
	}{
		{"ccy", []string{"--token", "work", "--opencode"}, true},
		{"ccy", []string{"-oc", "--", "x"}, true},
		{"ccy", []string{"--", "--opencode"}, false},
		{"ccy", []string{"--no-supervise"}, false},
		{"cc", []string{"--opencode"}, false},
	}
	for _, c := range opencodeCases {
		if got := Opencode(c.prefix, c.args); got != c.want {
			t.Errorf("Opencode %s %v: got %v", c.prefix, c.args, got)
		}
	}
}

// Supervised and its bash twin agree on what a restore of a record runs: the record's own
// choice, else whether its checkout ships the supervisor (issue lts-agentic-ccy#64).
func TestSupervisedGolden(t *testing.T) {
	shipping, bare := t.TempDir(), t.TempDir()
	shipSupervisor(t, shipping)
	supCases := []struct {
		name   string
		prefix string
		dir    string
		args   []string
		want   bool
	}{
		{"recorded --supervise", "ccy", bare, []string{"--token", "work", "--supervise", "--continue"}, true},
		{"recorded --no-supervise", "ccy", shipping, []string{"--no-supervise", "--continue"}, false},
		{"after -- is claude's word", "ccy", bare, []string{"--supervise", "--", "--no-supervise"}, true},
		{"the last choice wins", "ccy", bare, []string{"--no-supervise", "--supervise"}, true},
		{"cc never is", "cc", shipping, []string{"--model", "opus", "--continue"}, false},
		{"no choice, supervisor shipped", "ccy", shipping, []string{"--token", "work"}, true},
		{"no choice, no supervisor", "ccy", bare, []string{"--token", "work"}, false},
		{"only claude's word after --", "ccy", bare, []string{"--", "--supervise"}, false},
	}
	for _, c := range supCases {
		got, err := Supervised(c.prefix, c.dir, c.args)
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v", c.name, got, err)
		}
		want := "no"
		if c.want {
			want = "yes"
		}
		out := strings.TrimSpace(bashWithArgs(t, `ccy_registry_supervised "$@"`, append([]string{c.prefix, c.dir}, c.args...)...))
		if out != want {
			t.Errorf("%s: bash %q, want %q", c.name, out, want)
		}
	}
}

// Where the checkout cannot be looked in, or has no supervisor in an odd shape, the twins give
// the same answer (issue lts-agentic-ccy#64).
func TestSupervisedOddCheckouts(t *testing.T) {
	// With no choice recorded, a record that names no checkout cannot be told: an error, never
	// a guess (the bash twin refuses it too).
	if _, err := Supervised("ccy", "", []string{"--token", "work"}); err == nil {
		t.Error("a record with no checkout and no choice: want an error")
	}
	if out, err := bashFails(t, `ccy_registry_supervised "$@"`, "ccy", "", "--token", "work"); err == nil {
		t.Errorf("bash answered %q for a record with no checkout", out)
	}
	// A checkout that is a file cannot be looked in: both twins refuse it. A directory where the
	// supervisor should be is not the supervisor: both say no.
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Supervised("ccy", notDir, []string{"--token", "work"}); err == nil {
		t.Error("a checkout that is a file: want an error")
	}
	if out, err := bashFails(t, `ccy_registry_supervised "$@"`, "ccy", notDir, "--token", "work"); err == nil {
		t.Errorf("bash answered %q for a checkout that is a file", out)
	}
	// A path component of the supervisor's that is a file means the checkout ships none: both
	// twins say no, never an error.
	dotFile := t.TempDir()
	if err := os.WriteFile(filepath.Join(dotFile, ".claude"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Supervised("ccy", dotFile, nil); err != nil || got {
		t.Errorf(".claude is a file: got %v, %v", got, err)
	}
	if out := strings.TrimSpace(bashWithArgs(t, `ccy_registry_supervised "$@"`, "ccy", dotFile)); out != "no" {
		t.Errorf(".claude is a file: bash said %q", out)
	}
	asDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(asDir, SupervisorPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Supervised("ccy", asDir, nil); err != nil || got {
		t.Errorf("a directory at the supervisor's path: got %v, %v", got, err)
	}
	if out := strings.TrimSpace(bashWithArgs(t, `ccy_registry_supervised "$@"`, "ccy", asDir)); out != "no" {
		t.Errorf("bash said %q for a directory at the supervisor's path", out)
	}
}

// shipSupervisor puts the ccy supervisor where a checkout that uses the hooks daemon has it.
func shipSupervisor(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, SupervisorPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/usr/bin/env python3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTrampolineIsByteIdenticalToBashForPlainPaths(t *testing.T) {
	for _, c := range []struct{ path, name string }{
		{"/home/u/.local/state/ccy/sessions/ccy-proj", "ccy-proj"},
		{"/x/y_z-1.2/ccy@a+b:c=e%f", "ccy@a+b:c=e%f"},
		{"/home/u/.local/state/ccy/sessions/renamed-proj", "ccy-proj"},
	} {
		got := Trampoline(c.path, c.name, "ccy")
		want := bashWithArgs(t, `ccy_registry_trampoline "$1" "$2" "$3"`, c.path, c.name, "ccy")
		if got != want {
			t.Errorf("go %q, bash %q", got, want)
		}
	}
}

func TestTrampolineBehaviour(t *testing.T) {
	dir := t.TempDir()
	run := func(rec string, cmd ...string) (string, int) {
		t.Helper()
		if err := os.WriteFile(rec, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
			Name: "bash", Args: append([]string{"-c", Trampoline(rec, filepath.Base(rec), "ccy"), "ccy-tmux"}, cmd...),
			Stdin: strings.NewReader("\n"),
		})
		code := 0
		if exitErr, ok := errors.AsType[*execx.ExitError](err); ok {
			code = exitErr.Code
		} else if err != nil {
			t.Fatal(err)
		}
		if _, statErr := os.Stat(rec); statErr == nil {
			t.Errorf("the record %s was not removed", rec)
		}
		return string(res.Stdout) + string(res.Stderr), code
	}
	if out, code := run(filepath.Join(dir, "ccy-clean"), "true"); out != "" || code != 0 {
		t.Fatalf("clean: %q %d", out, code)
	}
	out, code := run(filepath.Join(dir, "ccy-fail"), "sh", "-c", "exit 7")
	if code != 7 || !strings.HasSuffix(out, "ccy exited with status 7. Press Enter to close this session.\n") {
		t.Fatalf("fail: %q %d", out, code)
	}
	if _, code := run(filepath.Join(dir, "ccy odd's \"name\" $x"), "true"); code != 0 {
		t.Fatalf("odd name: %d", code)
	}
	if got := Trampoline("", "ccy-x", "ccy"); !strings.Contains(got, "rm -f -- ''") {
		t.Fatalf("got %q", got)
	}
}

// A launcher that stops where nobody could answer did not end a session: the record is kept for
// the next restore, the held line says so in words verify-restore reads, and the reason the
// launcher wrote to the stop file the trampoline named is there to read. Any other status
// removes the record as before. A stop file left by an earlier start is cleared before the
// launcher runs (fedora-desktop#283).
func TestTrampolineKeepsTheRecordOnAnUnattendedStop(t *testing.T) {
	regdir := filepath.Join(t.TempDir(), "sessions")
	if err := os.MkdirAll(regdir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeStop := func(status int) string {
		return `mkdir -p "$(dirname "$` + StopEnv + `")" && printf 'token-used-up the token has no usage left\n' >"$` + StopEnv + `"; exit ` + strconv.Itoa(status)
	}
	for _, c := range []struct {
		status int
		kept   bool
		line   string
	}{
		{ExitUnattendedStop, true, "ccy " + screen.UnattendedStopText + " " + screen.EndedText},
		{1, false, "ccy exited with status 1. " + screen.EndedText},
		{ExitUnattendedStop + 1, false, fmt.Sprintf("ccy exited with status %d. %s", ExitUnattendedStop+1, screen.EndedText)},
	} {
		name := fmt.Sprintf("ccy-%d", c.status)
		rec := filepath.Join(regdir, name)
		if err := os.WriteFile(rec, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
			Name: "bash", Args: []string{"-c", Trampoline(rec, name, "ccy"), "ccy-tmux", "sh", "-c", writeStop(c.status)},
			Stdin: strings.NewReader("\n"),
		})
		if exitErr, ok := errors.AsType[*execx.ExitError](err); !ok || exitErr.Code != c.status {
			t.Fatalf("status %d: the trampoline ended with %v", c.status, err)
		}
		if _, statErr := os.Stat(rec); (statErr == nil) != c.kept {
			t.Errorf("status %d: record kept %v, want %v", c.status, statErr == nil, c.kept)
		}
		if got := string(res.Stdout) + string(res.Stderr); got != "\n"+c.line+"\n" {
			t.Errorf("status %d: printed %q, want %q", c.status, got, "\n"+c.line+"\n")
		}
		stop, found, err := ReadStop(regdir, name)
		if err != nil || !found || stop != (Stop{Reason: "token-used-up", Sentence: "the token has no usage left"}) {
			t.Errorf("status %d: stop %+v %v %v", c.status, stop, found, err)
		}
	}
	// The next start clears the earlier stop before the launcher runs.
	rec := filepath.Join(regdir, "ccy-again")
	if err := os.WriteFile(StopFile(regdir, "ccy-again"), []byte("token-used-up old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (execx.OS{}).Run(context.Background(), execx.Cmd{
		Name: "bash", Args: []string{"-c", Trampoline(rec, "ccy-again", "ccy"), "ccy-tmux", "true"}, Stdin: strings.NewReader("\n"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, found, err := ReadStop(regdir, "ccy-again"); found || err != nil {
		t.Fatalf("an earlier stop survived the next start: %v %v", found, err)
	}
}

// fedora-desktop#401: a record in a file named otherwise than its name= keeps its stop file under
// the session's name, where ReadStop looks: the earlier stop is cleared and the new one written
// there, and nothing is written under the file's name.
func TestTrampolineKeysTheStopFileByTheSessionsNameNotTheRecordsFile(t *testing.T) {
	regdir := filepath.Join(t.TempDir(), "sessions")
	for _, dir := range []string{regdir, filepath.Join(filepath.Dir(regdir), stoppedDir)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	rec := filepath.Join(regdir, "renamed-proj")
	if err := os.WriteFile(rec, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(StopFile(regdir, "ccy-proj"), []byte("token-select old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	launcher := `printf 'token-used-up the token has no usage left\n' >"$` + StopEnv + `"; exit ` + strconv.Itoa(ExitUnattendedStop)
	_, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash", Args: []string{"-c", Trampoline(rec, "ccy-proj", "ccy"), "ccy-tmux", "sh", "-c", launcher},
		Stdin: strings.NewReader("\n"),
	})
	if exitErr, ok := errors.AsType[*execx.ExitError](err); !ok || exitErr.Code != ExitUnattendedStop {
		t.Fatalf("the trampoline ended with %v", err)
	}
	stop, found, err := ReadStop(regdir, "ccy-proj")
	if err != nil || !found || stop.Reason != "token-used-up" {
		t.Fatalf("stop %+v %v %v", stop, found, err)
	}
	if _, err := os.Stat(StopFile(regdir, "renamed-proj")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a stop file was written under the record file's name: %v", err)
	}
}

// A stop file that is not one line of a reason word and a sentence is refused, never guessed.
func TestReadStopRefusesAMalformedFile(t *testing.T) {
	regdir := filepath.Join(t.TempDir(), "sessions")
	if err := os.MkdirAll(filepath.Join(filepath.Dir(regdir), "stopped"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"", "Token-Used-Up x\n", "token-used-up x\nmore\n", " x\n"} {
		if err := os.WriteFile(StopFile(regdir, "s"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReadStop(regdir, "s"); !errors.Is(err, ErrBadStop) {
			t.Errorf("%q: %v", body, err)
		}
	}
	if err := os.Chmod(StopFile(regdir, "s"), 0); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		if _, _, err := ReadStop(regdir, "s"); err == nil || errors.Is(err, ErrBadStop) {
			t.Errorf("unreadable: %v", err)
		}
	}
}

// The unattended stop's status is the one the launcher's ccy_unattended_stop exits with
// (lib/unattended-stop.bash), and the variable it reads is StopEnv.
func TestExitUnattendedStopIsTheLaunchersStatus(t *testing.T) {
	dir := t.TempDir()
	stop := filepath.Join(dir, "stopped", "ccy-x")
	script := `source "$1"; ccy_unattended_stop token-select "nobody could choose a token"`
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash", Args: []string{"-c", script, "bash", filepath.Join(repoRoot(t), "files/var/local/claude-yolo/lib/unattended-stop.bash")},
		Env: []string{StopEnv + "=" + stop},
	})
	if exitErr, ok := errors.AsType[*execx.ExitError](err); !ok || exitErr.Code != ExitUnattendedStop {
		t.Fatalf("ccy_unattended_stop ended with %v (stderr %s), want %d", err, res.Stderr, ExitUnattendedStop)
	}
	raw, err := os.ReadFile(filepath.Clean(stop))
	if err != nil || string(raw) != "token-select nobody could choose a token\n" {
		t.Fatalf("stop file %q %v", raw, err)
	}
}

func TestTrampolineShowsAHostilePrefixLiterally(t *testing.T) {
	dir := t.TempDir()
	for _, prefix := range []string{
		"my tool", "it's", `say "hi"`, "$(touch " + filepath.Join(dir, "pwned") + ")", "a;b", "`id`", "100%s", `back\nslash`, "two\nlines",
	} {
		rec := filepath.Join(dir, "rec")
		if err := os.WriteFile(rec, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
			Name: "bash", Args: []string{"-c", Trampoline(rec, "rec", prefix), "ccy-tmux", "sh", "-c", "exit 3"},
			Stdin: strings.NewReader("\n"),
		})
		if exitErr, ok := errors.AsType[*execx.ExitError](err); !ok || exitErr.Code != 3 {
			t.Fatalf("%q: want exit 3, got %v", prefix, err)
		}
		want := "\n" + prefix + " exited with status 3. Press Enter to close this session.\n"
		if got := string(res.Stdout) + string(res.Stderr); got != want {
			t.Errorf("%q: printed %q, want %q", prefix, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Fatal("the prefix was executed by the shell")
	}
}

func TestReadAllReportsEachUnreadableRecord(t *testing.T) {
	s := newStore(t)
	if got, err := s.ReadAll(); err != nil || len(got.Records) != 0 || len(got.Problems) != 0 {
		t.Fatalf("absent directory: %+v, %v", got, err)
	}
	for _, name := range []string{"ccy-b", "ccy-a"} {
		rec := sample()
		rec.Name = name
		if err := s.Write(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "ccy-bad"), []byte("garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "ccy-x.tmp.123"), []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(got.Records))
	for _, r := range got.Records {
		names = append(names, r.Name)
	}
	if !slices.Equal(names, []string{"ccy-a", "ccy-b"}) {
		t.Fatalf("records %v", names)
	}
	if len(got.Problems) != 1 || !errors.Is(got.Problems[0].Err, ErrUnreadable) || got.Problems[0].File != filepath.Join(s.Dir(), "ccy-bad") {
		t.Fatalf("problems %+v", got.Problems)
	}
	if !strings.Contains(got.Problems[0].Err.Error(), "does not start with 'ccy-session-record 1'") {
		t.Fatalf("text %q", got.Problems[0].Err)
	}
}

// A record that is not a regular file is a problem named by its path, never opened: a named pipe
// would block the read for ever (#195). List counts it unreadable too.
func TestARecordThatIsNotARegularFileIsAProblemNeverOpened(t *testing.T) {
	s := newStore(t)
	if err := s.Write(sample()); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(s.Dir(), "ccy-pipe")
	opened := fifotest.Plant(t, pipe)
	got, err := s.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Problems) != 1 || got.Problems[0].File != pipe || !errors.Is(got.Problems[0].Err, ErrUnreadable) ||
		!strings.Contains(got.Problems[0].Err.Error(), "is not a regular file") {
		t.Fatalf("problems %+v", got.Problems)
	}
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(list.UnreadableFiles, []string{pipe}) {
		t.Fatalf("unreadable %v", list.UnreadableFiles)
	}
	if opened() {
		t.Fatal("the pipe was opened")
	}
}

// fedora-desktop#396: a record's name= is not checked against its file's name, so ReadAll says
// which file each record came from, and a caller that removes one removes that file.
func TestReadAllNamesTheFileOfEachRecord(t *testing.T) {
	s := newStore(t)
	if err := s.Write(sample()); err != nil {
		t.Fatal(err)
	}
	body := "ccy-session-record 1\nname=ccy-claimed\ndir=/d\nlauncher=/l\nprefix=ccy\nrestore=yes\n"
	if err := os.WriteFile(filepath.Join(s.Dir(), "ccy-file"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(s.Dir(), "ccy-file"), filepath.Join(s.Dir(), sample().Name)}
	if len(got.Records) != 2 || got.Records[0].Name != "ccy-claimed" || !slices.Equal(got.Files, want) {
		t.Fatalf("records %+v files %v", got.Records, got.Files)
	}
}

// RemoveFile deletes one file of the registry by its path, and refuses a path that is not a
// file directly in the registry directory.
func TestRemoveFileRemovesOnlyAFileInTheRegistry(t *testing.T) {
	s := newStore(t)
	if err := s.Write(sample()); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.Dir(), sample().Name)
	outside := filepath.Join(t.TempDir(), "other")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{outside, s.Dir(), filepath.Join(s.Dir(), "sub", "x"), filepath.Join(s.Dir(), "..", "x")} {
		if err := s.RemoveFile(bad); err == nil {
			t.Fatalf("%s: want a refusal", bad)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("the file outside is kept: %v", err)
	}
	if err := s.RemoveFile(file); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed: %v", err)
	}
}

func TestReadAllFailsWhenTheDirectoryCannotBeListed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sessions")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(file).ReadAll(); err == nil || !strings.Contains(err.Error(), "could not list the session registry") {
		t.Fatalf("got %v", err)
	}
}

// bashWithArgs runs a snippet with the registry library sourced and the given words as $1....
func bashWithArgs(t *testing.T, snippet string, args ...string) string {
	t.Helper()
	root := repoRoot(t)
	script := "set -euo pipefail\nprint_error() { printf 'ERROR: %s\\n' \"$*\" >&2; }\nsource \"$1\"\nshift\n" + snippet
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash", Args: append([]string{"-c", script, "bash", filepath.Join(root, "files/var/local/claude-yolo/lib/session-registry.bash")}, args...),
		Env: []string{"CCY_STATE_DIR=" + t.TempDir()},
	})
	if err != nil {
		t.Fatalf("bash: %v\nstderr: %s", err, res.Stderr)
	}
	return string(res.Stdout)
}

// bashFails is bashWithArgs that returns the snippet's failure (a non-zero status, with its
// stderr) instead of ending the test.
func bashFails(t *testing.T, snippet string, args ...string) (string, error) {
	t.Helper()
	root := repoRoot(t)
	script := "set -euo pipefail\nprint_error() { printf 'ERROR: %s\\n' \"$*\" >&2; }\nsource \"$1\"\nshift\n" + snippet
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash", Args: append([]string{"-c", script, "bash", filepath.Join(root, "files/var/local/claude-yolo/lib/session-registry.bash")}, args...),
		Env: []string{"CCY_STATE_DIR=" + t.TempDir()},
	})
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return string(res.Stdout), fmt.Errorf("exit %d; stderr: %s", res.ExitCode, res.Stderr)
	}
	return string(res.Stdout), nil
}
