package sessions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ccylaunch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// The launch argv the declare tests give: a token, a key (in the checkout, which declareHost
// makes, since a key that is not there is refused), a compose answer, two one-shot arguments a
// launch drops, and claude's own words after `--`.
var declaredLaunch = []string{"--token", "work", "--ssh-key", "keys/id_github", "--rebuild", "--compose", "start", "--prompt", "hi", "--", "--model", "opus"}

// declareHost is a host with no live session and restore on, run as an ordinary user.
func declareHost(h *harness) string {
	restoreHost(h)
	restoreOn(h, true)
	asUser(h)
	dir := realDir(h.t, h, "work/proj")
	h.write("work/proj/keys/id_github", "key")
	return dir
}

// asUser makes the run an ordinary user's, whoever runs the tests.
func asUser(h *harness) { h.app.Getuid = func() int { return 1000 } }

func declare(extra ...string) []string {
	return append(append([]string{"declare"}, extra...), declaredLaunch...)
}

// recordBytes is the ccy-proj record as it is on disk.
func recordBytes(t *testing.T, h *harness) string {
	t.Helper()
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(regdir, "ccy-proj")))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func sessionsRepoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for dir := wd; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, statErr := os.Stat(filepath.Join(dir, "files/var/local/claude-yolo/lib/session-registry.bash")); statErr == nil {
			return dir
		}
	}
	t.Fatalf("repo root not found above %s", wd)
	return ""
}

// launcherBash runs a snippet in dir with the launcher's real libraries sourced.
func launcherBash(t *testing.T, dir, stateDir, snippet string, args ...string) string {
	t.Helper()
	lib := filepath.Join(sessionsRepoRoot(t), "files/var/local/claude-yolo/lib")
	script := "set -euo pipefail\nsource \"$1/common-pure.bash\"\nsource \"$1/session-registry.bash\"\nshift\ncd \"$1\"\nshift\n" + snippet
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash", Args: append([]string{"-c", script, "bash", lib, dir}, args...),
		Env: []string{"CCY_STATE_DIR=" + stateDir, "PATH=/usr/bin:/bin"},
	})
	if err != nil {
		t.Fatalf("bash: %v\nstderr: %s", err, res.Stderr)
	}
	return string(res.Stdout)
}

// A declared record is byte for byte the record the launcher's own writer makes for the same
// session launched with the same argv (its name from get_project_name, its arguments through
// the launcher's replay filter, its compose answer as the launch records it), with the fresh mark.
// restore --check then calls it RESTORABLE.
func TestDeclareWritesTheLaunchersRecordAndCheckJudgesItRestorable(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	exitCodeIs(t, h.run(declare("--fresh-if-no-conversation", dir, "--")...), 0, h)
	if h.stdout() != "ccy-proj DECLARED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	theirs := launcherBash(t, dir, t.TempDir(), `name="ccy-$(get_project_name)"
mapfile -t launch < <(ccy_registry_launch_args "$@")
mapfile -t replay < <(ccy_registry_replay_args ccy "${launch[@]}")
ccy_registry_write --compose started --fresh yes "$name" "$PWD" /var/local/claude-yolo/claude-yolo ccy yes "${replay[@]}"
cat "$(ccy_registry_dir)/$name"`, declaredLaunch...)
	if got := recordBytes(t, h); got != theirs {
		t.Fatalf("declared record:\n%s\nlauncher's record:\n%s", got, theirs)
	}

	h.out.Reset()
	exitCodeIs(t, h.run("restore", "--check"), 0, h)
	if h.stdout() != "ccy-proj RESTORABLE\n" {
		t.Fatalf("check stdout %q", h.stdout())
	}
	h.errOut.Reset()
	exitCodeIs(t, h.run("restore", "--dry-run"), 0, h)
	contains(t, "dry run", h.stderr(), "would start ccy-proj fresh in "+dir+" (no conversation to resume).")
}

// lts-agentic-ccy#118: a cc- name declares a cc record, byte for byte the one cc's own launch
// writes (the cc launcher, prefix cc, the words through cc's replay filter); restore --check
// calls it RESTORABLE, and the restore starts it with its --token and --teams, so cc starts on
// that token with no chooser.
func TestDeclareMakesACCRecordTheRestoreStarts(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	launch := []string{"--token", "fine", "--teams", "1@alpha", "first message"}
	exitCodeIs(t, h.run(append([]string{"declare", "--name", "cc-proj", "--fresh-if-no-conversation", dir, "--"}, launch...)...), 0, h)
	if h.stdout() != "cc-proj DECLARED\n" {
		t.Fatalf("stdout %q; stderr %q", h.stdout(), h.stderr())
	}
	theirs := launcherBash(t, dir, t.TempDir(), `mapfile -t launch < <(ccy_registry_launch_args "$@")
mapfile -t replay < <(ccy_registry_replay_args cc "${launch[@]}")
ccy_registry_write --fresh yes cc-proj "$PWD" /var/local/claude-code/cc cc yes "${replay[@]}"
cat "$(ccy_registry_dir)/cc-proj"`, launch...)
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Clean(filepath.Join(regdir, "cc-proj")))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != theirs {
		t.Fatalf("declared record:\n%s\ncc's record:\n%s", got, theirs)
	}

	h.out.Reset()
	exitCodeIs(t, h.run("restore", "--check"), 0, h)
	if h.stdout() != "cc-proj RESTORABLE\n" {
		t.Fatalf("check stdout %q; stderr %q", h.stdout(), h.stderr())
	}
	exitCodeIs(t, h.run("restore"), 0, h)
	calls := startedSessions(h)
	if len(calls) != 1 || !strings.Contains(calls[0].Line(), "--token fine --teams 1@alpha") || strings.Contains(calls[0].Line(), "first message") {
		t.Fatalf("started %v", h.ran())
	}
}

// A cc record is refused what a cc launch would not record or a restore not start: --no-restore,
// and a word cc would pass to claude.
func TestDeclareRefusesACCRecordTheRestoreCouldNotStart(t *testing.T) {
	for _, launch := range [][]string{{"--no-restore"}, {"--settings", "/tmp/s.json"}, {"--token", "gone"}} {
		h := newHarness(t)
		dir := declareHost(h)
		h.tokens.missing = map[string]bool{"gone": true}
		exitCodeIs(t, h.run(append([]string{"declare", "--name", "cc-proj", dir, "--"}, launch...)...), 1, h)
		if h.stdout() != "" {
			t.Errorf("%q: stdout %q", launch, h.stdout())
		}
	}
}

func TestDeclaringTheSameRecordAgainChangesNothingEvenWhileItRuns(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	args := declare("--fresh-if-no-conversation", dir, "--")
	exitCodeIs(t, h.run(args...), 0, h)
	before := recordBytes(t, h)
	h.sessions("ccy-proj 0 " + dir)
	h.out.Reset()
	exitCodeIs(t, h.run(args...), 0, h)
	if h.stdout() != "ccy-proj UNCHANGED\n" || recordBytes(t, h) != before {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestADifferentRecordUnderTheNameIsReplacedOnlyWhenAskedAndNeverWhileLive(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	exitCodeIs(t, h.run(declare("--fresh-if-no-conversation", dir, "--")...), 0, h)
	before := recordBytes(t, h)
	other := []string{"declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh"}

	h.out.Reset()
	exitCodeIs(t, h.run(other...), 1, h)
	contains(t, "refusal", h.stderr(), "ccy-proj already has a different record", "--replace")
	if recordBytes(t, h) != before || h.stdout() != "" {
		t.Fatal("a refused declare changed the record or printed a verdict")
	}

	h.sessions()
	h.out.Reset()
	exitCodeIs(t, h.run(append([]string{"declare", "--replace"}, other[1:]...)...), 0, h)
	if h.stdout() != "ccy-proj REPLACED\n" || !strings.Contains(recordBytes(t, h), "arg=--no-ssh\n") {
		t.Fatalf("stdout %q", h.stdout())
	}
}

// R63: a converge that declares a session while it runs under a record that is not the declared
// one (its launch's, or an older declaration) is deferred, rc 0, writing nothing, with or
// without --replace; the record is written by a declare run after the session stops.
func TestADifferentRecordWhileTheSessionRunsIsDeferredAndNothingIsWritten(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "replace"}[replace], func(t *testing.T) {
			h := newHarness(t)
			dir := declareHost(h)
			exitCodeIs(t, h.run(declare("--fresh-if-no-conversation", dir, "--")...), 0, h)
			before := recordBytes(t, h)
			h.sessions("ccy-proj 0 " + dir)
			args := []string{"declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh"}
			if replace {
				args = append([]string{"declare", "--replace"}, args[1:]...)
			}
			h.out.Reset()
			h.errOut.Reset()
			exitCodeIs(t, h.run(args...), 0, h)
			if h.stdout() != "ccy-proj DEFERRED\n" {
				t.Fatalf("stdout %q", h.stdout())
			}
			contains(t, "deferral", h.stderr(),
				"ccy-proj is running with a record that is not the declared one",
				"nothing is written while it runs",
				"run declare again after it stops", "--replace")
			if recordBytes(t, h) != before {
				t.Fatal("a declare over a live session changed its record")
			}
		})
	}
}

func TestALiveSessionWithNoRecordIsDeferredAndNothingIsWritten(t *testing.T) {
	for _, extra := range [][]string{nil, {"--replace"}} {
		h := newHarness(t)
		dir := declareHost(h)
		h.sessions("ccy-proj 1 " + dir)
		exitCodeIs(t, h.run(declare(append(extra, "--fresh-if-no-conversation", dir, "--")...)...), 0, h)
		if h.stdout() != "ccy-proj DEFERRED\n" {
			t.Fatalf("stdout %q", h.stdout())
		}
		contains(t, "deferral", h.stderr(), "ccy-proj is running with no record",
			"nothing is written while it runs", "run declare again after it stops")
		regdir, err := registry.Dir(h.app.Getenv)
		if err != nil {
			t.Fatal(err)
		}
		if _, statErr := os.Stat(filepath.Join(regdir, "ccy-proj")); !os.IsNotExist(statErr) {
			t.Fatal("a deferred declare left a record")
		}
		h.sessions()
		h.out.Reset()
		exitCodeIs(t, h.run(declare("--fresh-if-no-conversation", dir, "--")...), 0, h)
		if h.stdout() != "ccy-proj DECLARED\n" {
			t.Fatalf("after the stop, stdout %q", h.stdout())
		}
	}
}

func TestTheNameCanBeGivenAndIsAccountedForInTheCheck(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	exitCodeIs(t, h.run("declare", "--name", "ccy-dev-box", "--fresh-if-no-conversation", dir, "--", "--no-ssh"), 0, h)
	if h.stdout() != "ccy-dev-box DECLARED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	for _, bad := range []string{"dev-box", "ccy-", "ccy-a/b", "ccy-a.b", "cc-", "cc-a.b", "ccx-dev"} {
		h.out.Reset()
		exitCodeIs(t, h.run("declare", "--name", bad, "--fresh-if-no-conversation", dir), 64, h)
	}
}

// Declare refuses whatever the boot restore could not start, and writes nothing.
func TestDeclareRefusesARecordTheRestoreCouldNotStart(t *testing.T) {
	cases := []struct {
		label string
		args  []string
		says  string
	}{
		{"unmarked, no conversation", []string{}, "no-conversation"},
		{"no bus", []string{"--fresh-if-no-conversation", "@dir", "--", "--no-bus"}, "without the agent team bus"},
		{"opted out", []string{"--fresh-if-no-conversation", "@dir", "--", "--no-restore"}, "--no-restore"},
		{"opencode", []string{"--fresh-if-no-conversation", "@dir", "--", "--opencode"}, "opencode"},
		{"bad compose", []string{"--fresh-if-no-conversation", "@dir", "--", "--compose", "maybe"}, "--compose"},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			h := newHarness(t)
			dir := declareHost(h)
			args := c.args
			if len(args) == 0 {
				args = []string{"@dir"}
			}
			full := []string{"declare"}
			for _, a := range args {
				full = append(full, strings.ReplaceAll(a, "@dir", dir))
			}
			exitCodeIs(t, h.run(full...), 1, h)
			contains(t, c.label, h.stderr(), c.says)
			regdir, err := registry.Dir(h.app.Getenv)
			if err != nil {
				t.Fatal(err)
			}
			if _, statErr := os.Stat(filepath.Join(regdir, "ccy-proj")); !os.IsNotExist(statErr) {
				t.Fatal("a refused declare left a record")
			}
		})
	}
}

// fedora-desktop#270: in a project with compose files, a declare with no --compose start|skip
// would write a record whose first restore stops at the compose question, so it is refused,
// naming the flag; --compose skip (or start) writes it with its answer. --help says how.
func TestDeclareInAComposeProjectNeedsAComposeAnswer(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	h.write("work/proj/docker-compose.yml", "services: {}\n")
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh"), 1, h)
	contains(t, "refusal", h.stderr(), "nothing is declared: the boot restore could not start ccy-proj (no-compose-answer)",
		"provisioned without a compose answer", "docker-compose.yml", "-- --compose start|skip")
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(regdir, "ccy-proj")); !os.IsNotExist(statErr) {
		t.Fatal("a refused declare left a record")
	}
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh", "--compose", "skip"), 0, h)
	contains(t, "answered", recordBytes(t, h), "compose=declined\n")

	h.out.Reset()
	exitCodeIs(t, h.run("--help"), 0, h)
	contains(t, "help", strings.Join(strings.Fields(h.stdout()), " "), "--compose start|skip among CCY-ARGS becomes the record's compose= answer")
}

// fedora-desktop#283: declare judges the --token as restore --check does, so it writes no record
// the next boot could not start on a used-up token.
func TestDeclareOnAUsedUpTokenIsRefused(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	h.tokens.usage = map[string]ccylaunch.Usability{
		"/tokens/spent.2099-01-01.token": {Name: "spent", State: ccylaunch.UsageUsedUp, UsedUp: []ccylaunch.UsedUpLimit{{Label: "5-hour"}}},
	}
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh", "--token", "spent"), 1, h)
	contains(t, "refusal", h.stderr(), "nothing is declared: the boot restore could not start ccy-proj (token-used-up)",
		"5-hour limit used up; the API gave no time it clears")
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(regdir, "ccy-proj")); !os.IsNotExist(statErr) {
		t.Fatal("a refused declare left a record")
	}
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh", "--token", "fine"), 0, h)
}

func TestDeclareRefusesADirectoryTheRestoreCouldNotStartIn(t *testing.T) {
	h := newHarness(t)
	declareHost(h)
	file := h.write("plainfile", "x")
	for _, c := range []struct {
		dir  string
		code term.ExitCode
	}{
		{filepath.Join(h.root, "absent"), 1},
		{file, 1},
		{"relative/dir", 64},
		{h.root + "/work/../work/proj", 64},
		{h.root + "/work/proj/", 64},
	} {
		h.errOut.Reset()
		exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", c.dir), c.code, h)
	}
}

func TestDeclareSaysADirectoryItCouldNotLookAtIsNotAbsent(t *testing.T) {
	h := newHarness(t)
	declareHost(h)
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", loopAt(t, h, "loop")), 1, h)
	contains(t, "cause", h.stderr(), "could not be looked at")
	if strings.Contains(h.stderr(), "is not a directory") {
		t.Fatalf("a directory that could not be looked at is not a non-directory: %s", h.stderr())
	}
}

// A restore unit whose enabled state cannot be looked at (a loop above the wants link) is said, but
// the record is already written, so the verdict line is still printed: the failure never hides it.
func TestDeclareStillPrintsTheVerdictWhenTheRestoreUnitCannotBeLookedAt(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	wants := filepath.Join(h.env["HOME"], ".config", "systemd", "user", "default.target.wants")
	if err := os.RemoveAll(wants); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(wants), wants); err != nil {
		t.Fatal(err)
	}
	exitCodeIs(t, h.run(declare("--fresh-if-no-conversation", dir, "--")...), 1, h)
	if h.stdout() != "ccy-proj DECLARED\n" {
		t.Fatalf("the verdict was lost: stdout %q", h.stdout())
	}
	contains(t, "cause", h.stderr(), "cannot tell whether session restore is enabled")
	if recordBytes(t, h) == "" {
		t.Fatal("record not written")
	}
}

func TestDeclareUsageMistakes(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	for _, args := range [][]string{
		{"declare"},
		{"declare", "--bogus", dir},
		{"declare", "--name"},
		{"declare", dir, "extra"},
	} {
		exitCodeIs(t, h.run(args...), 64, h)
	}
}

func TestDeclareRefusesRootAndSaysWhenRestoreIsOff(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	asUser(h)
	dir := realDir(t, h, "work/proj")
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh"), 0, h)
	contains(t, "restore off", h.stderr(), "session restore is off for this user")

	h.app.Getuid = func() int { return 0 }
	exitCodeIs(t, h.run("declare", "--fresh-if-no-conversation", dir, "--", "--no-ssh"), 1, h)
	contains(t, "root", h.stderr(), "as the user whose session it is, not root")
}

// The name is the launcher's own (get_project_name), for folders under a generic parent and not.
func TestTheDefaultNameIsTheLaunchersProjectName(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"work/proj", "Clients/My.Site", "src/Some Thing", "a-b/c_d"} {
		dir := filepath.Join(root, rel)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		want := strings.TrimSpace(launcherBash(t, dir, t.TempDir(), `get_project_name`))
		if got := projectName(dir); got != want {
			t.Errorf("%s: go %q, launcher %q", rel, got, want)
		}
	}
}
