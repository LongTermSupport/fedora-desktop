package teamchatlaunch

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// fakeForeground is the session cc-run starts as its child: the command it was given, the
// extra settings file as it stood then, and the exit it answers.
type fakeForeground struct {
	cmds  []execx.Cmd
	extra []string
	exit  execx.Exit
}

func (f *fakeForeground) Foreground(c execx.Cmd) (execx.Exit, error) {
	f.cmds = append(f.cmds, c)
	if i := slices.Index(c.Args, "--extra-settings"); i >= 0 {
		data, err := os.ReadFile(c.Args[i+1])
		f.extra = append(f.extra, string(data)+"|"+err2s(err))
	}
	return f.exit, nil
}

func err2s(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

const denyJSON = `{"permissions":{"deny":["Read(~/.config/Element/**)"]}}`

// ccWorld is a cc-run world: verbsWorld with the files a host cc launch reads, in a scratch
// tree, and the session's private directory.
type ccWorld struct {
	*verbsWorld
	fg  *fakeForeground
	tmp string
	cc  CC
}

func newCC(t *testing.T) *ccWorld {
	t.Helper()
	w := &ccWorld{verbsWorld: newVerbs(t), fg: &fakeForeground{}, tmp: t.TempDir()}
	dir := t.TempDir()
	w.cc = CC{
		V1Kit: filepath.Join(dir, "agent-bus/kit"), DenySettings: filepath.Join(dir, "cc-teams-settings.json"),
		CCClaude: "/var/local/claude-code/cc-claude", TeamchatKit: filepath.Join(dir, "teamchat/kit/current"),
	}
	for name, body := range map[string]string{
		w.cc.V1Kit + "/pingbus": "", w.cc.V1Kit + "/pingbus-status-line": "", w.cc.V1Kit + "/settings.json": `{"a":1}`,
		w.cc.V1Kit + "/plugin/pingbus/.claude-plugin/plugin.json": "{}", w.cc.DenySettings: denyJSON,
		w.cc.TeamchatKit + "/settings.json": "{}", w.cc.TeamchatKit + "/plugin/teamchat/.claude-plugin/plugin.json": "{}",
	} {
		writeTestFile(t, name, body)
	}
	w.verbs.CC, w.verbs.Foreground = w.cc, w.fg
	w.verbs.Hostname = func() (string, error) { return testMachine, nil }
	return w
}

func writeTestFile(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (w *ccWorld) ccRun(session, seats, bus string, claudeArgs ...string) term.ExitCode {
	return w.run(append([]string{"cc-run", w.tmp, w.checkout, session, "4242", seats, bus, "--"}, claudeArgs...)...)
}

// dormantV1 is ccRun's arguments run through the dormant ccRunV1 (no verb reaches it since the v1
// deactivation), as Run would run them; its tests hold it until v1's code is deleted.
func (w *ccWorld) dormantV1(session, pid, seats, bus string, claudeArgs ...string) term.ExitCode {
	w.out.Reset()
	w.err.Reset()
	l, err := parseCCRun(append([]string{w.tmp, w.checkout, session, pid, seats, bus, "--"}, claudeArgs...))
	if err != nil {
		w.t.Fatal(err)
	}
	code, err := w.verbs.ccRunV1(w.t.Context(), l)
	if err != nil {
		return w.verbs.fail("cc-run", err)
	}
	return code
}

// (b) H1's line: the seats taken through Launch.Run with no mounts, desired.json written, then
// teamchat run as a child with cc's deny rules as extra settings and the teamchat prompt line.
func TestCCRunOnTeamchatRunsTheSessionAsAChild(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--model", "opus"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	session := mustSession(t, "cc-s1")
	if len(w.taker.took) != 1 || w.taker.took[0].Session != session || w.initArgs != nil {
		t.Fatalf("took %+v, init %q", w.taker.took, w.initArgs)
	}
	if _, err := os.Stat(w.store.DesiredFile(session)); err != nil {
		t.Fatalf("desired.json: %v", err)
	}
	extra := w.tmp + "/cc-deny.json"
	want := []string{
		"run", "--claude", "--kind", "host", "--state", w.store.Session(session), "--desired", w.store.Control(session),
		"--extra-settings", extra, "--", w.cc.CCClaude, "--", "claude", "--append-system-prompt", TeamchatPrompt, "--model", "opus",
	}
	if len(w.fg.cmds) != 1 || w.fg.cmds[0].Name != "teamchat" || !slices.Equal(w.fg.cmds[0].Args, want) {
		t.Fatalf("started %+v\nwant teamchat %q", w.fg.cmds, want)
	}
	if !slices.Equal(w.fg.cmds[0].Env, []string{"PINGBUS_MEMBERSHIP=off", testSeatHost}) {
		t.Errorf("env %q", w.fg.cmds[0].Env)
	}
	if !slices.Equal(w.fg.extra, []string{denyJSON + "|"}) {
		t.Errorf("extra settings %q", w.fg.extra)
	}
	// The session ended with a status: its record is removed, then its seats are released.
	if !slices.Equal(w.forgot, []string{"cc-s1"}) || len(w.exec.Execs()) != 0 {
		t.Errorf("forgot %q, execs %v", w.forgot, w.exec.Execs())
	}
	if !strings.Contains(TeamchatPrompt, "teamchat") || strings.Contains(TeamchatPrompt, "pingbus") {
		t.Errorf("prompt %q", TeamchatPrompt)
	}
}

// Issue lts-agentic-ccy#117: cc's record was written before its chooser picked, so a bare
// --teams is still in it; once the seats are taken they go into the record, before claude
// starts, so a restore replays them and asks nothing. A record that cannot be given them stops
// the launch, which ends the session, and never runs one that the next boot would lose.
func TestCCRunOnTeamchatRecordsTheSeatsTaken(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--resume", "0f1e2d3c-4b5a-4968-8776-655443322110"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if !slices.Equal(w.recorded, []string{"cc-s1 1@alpha"}) || len(w.taker.took) != 1 || len(w.fg.cmds) != 1 {
		t.Fatalf("recorded %q, took %d, started %d", w.recorded, len(w.taker.took), len(w.fg.cmds))
	}

	w = newCC(t)
	w.pool("repo.1+site.host")
	w.recordErr = errors.New("its recorded arguments hold '--model', which needs a value after it")
	code := w.ccRun("cc-s1", "1@alpha", "false")
	if code != term.ExitFailure || len(w.fg.cmds) != 0 || !slices.Equal(w.forgot, []string{"cc-s1"}) ||
		!strings.Contains(w.err.String(), "'--model'") {
		t.Fatalf("a record not given its seats: exit %d, started %d, forgot %q: %s", code, len(w.fg.cmds), w.forgot, w.err)
	}
}

// Issue 444: a host session's end, whatever ended it, first carries the conversation it ended in
// into its seats' records as a cc one, run in cc's working directory, so a host seat's
// conversation is found later; nothing to carry is said, and a record that cannot be written is a
// failure that still ends the session.
func TestCCRunOnTeamchatRecordsTheHostSeatsConversationFirst(t *testing.T) {
	for name, exit := range map[string]execx.Exit{"a status": {Code: 0}, "a signal": {Code: 129, Received: []os.Signal{syscall.SIGHUP}}} {
		w := newCC(t)
		w.pool("repo.1+site.host")
		w.holder.holdings = []seat.Holding{holding(t, "cc-s1", "repo.1+site.host")}
		w.fg.exit = exit
		w.sync = conversation.Synced{ID: "0f1e2d3c-4b5a-4968-8776-655443322110", List: "1@alpha"}
		w.runDir = filepath.Join(w.checkout, "sub")
		w.verbs.Getwd = func() (string, error) { return w.runDir, nil }
		w.ccRun("cc-s1", "1@alpha", "false")
		if !slices.Equal(w.synced, []string{"host cc-s1"}) || len(w.holder.calls) == 0 {
			t.Fatalf("%s: synced %q, calls %q", name, w.synced, w.holder.calls)
		}
		if !strings.Contains(w.err.String(), "the host seats 1@alpha last ran conversation 0f1e2d3c-4b5a-4968-8776-655443322110") {
			t.Errorf("%s: stderr %q", name, w.err)
		}
	}
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.sync = conversation.Synced{List: "1@alpha", Nothing: "no conversation"}
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK || !strings.Contains(w.err.String(), "left as they were: no conversation") {
		t.Fatalf("nothing to carry: exit %d: %s", code, w.err)
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	w.syncErr = errors.New("disk full")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitFailure || !slices.Equal(w.forgot, []string{"cc-s1"}) || !strings.Contains(w.err.String(), "disk full") {
		t.Fatalf("a record not written: exit %d, forgot %q: %s", code, w.forgot, w.err)
	}
}

// Issue 444's open half: a plain host cc launch resumes the conversation its seats recorded as a
// host one run here, and says so; --fresh starts a new one (and never reaches claude); a selector
// of the person's own is theirs; seats with no record start a new one; a record that cannot be
// resumed is refused before any seat is taken, naming the ways on.
func TestCCRunOnTeamchatResumesTheHostSeatsConversation(t *testing.T) {
	const conv = "0f1e2d3c-4b5a-4968-8776-655443322110"
	argsOf := func(w *ccWorld) []string {
		t.Helper()
		if len(w.fg.cmds) != 1 {
			t.Fatalf("started %+v: %s", w.fg.cmds, w.err)
		}
		args := w.fg.cmds[0].Args
		return args[slices.Index(args, TeamchatPrompt)+1:]
	}
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.hostSeated, w.hostSeatedErr = conversation.Seated{ID: conv}, nil
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--model", "opus"); code != term.ExitOK || !slices.Equal(argsOf(w), []string{"--model", "opus", "--resume", conv}) {
		t.Fatalf("plain: exit %d, claude %q: %s", code, argsOf(w), w.err)
	}
	if !strings.Contains(w.err.String(), "resuming the conversation "+conv+" that the host seats 1@alpha recorded") || !strings.Contains(w.err.String(), "cc --teams alpha --fresh") {
		t.Errorf("plain: stderr %q", w.err)
	}
	if !slices.Equal(w.hostAsked, []string{"1@alpha"}) {
		t.Errorf("asked for %q", w.hostAsked)
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	w.hostSeated, w.hostSeatedErr = conversation.Seated{ID: conv}, nil
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--fresh"); code != term.ExitOK || len(argsOf(w)) != 0 {
		t.Fatalf("--fresh: exit %d, claude %q", code, argsOf(w))
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	w.hostSeated, w.hostSeatedErr = conversation.Seated{ID: conv}, nil
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--resume", "11111111-2222-4333-8444-555555555555"); code != term.ExitOK ||
		!slices.Equal(argsOf(w), []string{"--resume", "11111111-2222-4333-8444-555555555555"}) {
		t.Fatalf("own selector: exit %d, claude %q", code, argsOf(w))
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK || len(argsOf(w)) != 0 {
		t.Fatalf("never used: exit %d, claude %q", code, argsOf(w))
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	w.hostSeatedErr = &conversation.SeatError{Case: conversation.CaseNoTranscript, Err: errors.New("the transcript is gone")}
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitUsage || len(w.fg.cmds) != 0 || len(w.taker.took) != 0 ||
		!strings.Contains(w.err.String(), "the transcript is gone") || !strings.Contains(w.err.String(), "cc --teams alpha --fresh") {
		t.Fatalf("cannot resume: exit %d, took %+v: %s", code, w.taker.took, w.err)
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--fresh", "-c"); code != term.ExitUsage || len(w.taker.took) != 0 {
		t.Fatalf("--fresh with a selector: exit %d: %s", code, w.err)
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	w.hostSeatedErr = errors.New("the record is unreadable")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitFailure || len(w.taker.took) != 0 || !strings.Contains(w.err.String(), "unreadable") {
		t.Fatalf("a record that cannot be read: exit %d: %s", code, w.err)
	}
}

// Register R65: a cc launch on teamchat retires the cc v1 membership an earlier launch of the same
// name left, after its take; a refused take keeps it, and a failed removal ends the session's seats.
func TestCCRunOnTeamchatRetiresTheNamesV1Membership(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	dir := w.leftoverV1(membership.CCDir(w.runtime(), "cc-s1"))
	w.taker.err = seat.ErrHeld
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitBusy || !exists(t, dir) {
		t.Fatalf("a refused take: exit %d, v1 membership kept %v", code, exists(t, dir))
	}
	w.taker.err = nil
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK || exists(t, dir) {
		t.Fatalf("exit %d, v1 membership left %v: %s", code, exists(t, dir), w.err)
	}
	w = newCC(t)
	w.pool("repo.1+site.host")
	writeTestFile(t, filepath.Dir(membership.CCDir(w.runtime(), "cc-s1")), "not a directory")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitFailure || len(w.fg.cmds) != 0 || !slices.Equal(w.forgot, []string{"cc-s1"}) {
		t.Fatalf("exit %d, started %+v, forgot %q: %s", code, w.fg.cmds, w.forgot, w.err)
	}
}

// Register R55: cc takes a host seat only; a podman seat named for it is refused before anything
// is taken or started.
func TestCCRunOnTeamchatRefusesAPodmanSeat(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.podman")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitUsage {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if len(w.taker.took) != 0 || len(w.fg.cmds) != 0 {
		t.Fatalf("took %+v, started %+v", w.taker.took, w.fg.cmds)
	}
	if !strings.Contains(w.err.String(), "1@alpha is a podman seat (repo.1+site.podman), and this is a cc (host) launch") {
		t.Errorf("stderr %q", w.err)
	}
}

// (b) A status ends the session whatever it is; the tool's own code is the documented one.
func TestCCRunOnTeamchatEndsOnAnyStatus(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.holder.holdings = []seat.Holding{holding(t, "cc-s1", "repo.1+site.host")}
	w.fg.exit = execx.Exit{Code: 3}
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitFailure {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if !slices.Equal(w.holder.calls, []string{"forget cc-s1", "release repo.1+site.host cc-s1"}) || !w.holder.closed {
		t.Errorf("calls %q, closed %v", w.holder.calls, w.holder.closed)
	}
}

// Issue #448 defect 1: host cc's end carries the conversation it ended in into its seats' records
// as cc's, before its record is forgotten, whatever the status: a reboot's SIGTERM included, so
// the seats resume it on a restore even once the session's own state is gone.
func TestCCRunOnTeamchatRecordsTheSeatsConversationAsCCs(t *testing.T) {
	for _, exit := range []execx.Exit{{Code: 0}, {Code: 3}, {Code: 143, Received: []os.Signal{syscall.SIGTERM}}} {
		w := newCC(t)
		w.pool("repo.1+site.host")
		w.holder.holdings = []seat.Holding{holding(t, "cc-s1", "repo.1+site.host")}
		w.sync = conversation.Synced{ID: "0f1e2d3c-4b5a-4968-8776-655443322110", List: "1@alpha"}
		w.fg.exit = exit
		w.ccRun("cc-s1", "1@alpha", "false")
		if !slices.Equal(w.synced, []string{"host cc-s1"}) || len(w.syncedBy) != 0 || w.forgotBeforeSync != 0 {
			t.Fatalf("exit %+v: synced %q by %q: %s", exit, w.synced, w.syncedBy, w.err)
		}
		if !strings.Contains(w.err.String(), "on their next launch: cc --teams alpha\n") {
			t.Fatalf("exit %+v: %s", exit, w.err)
		}
	}
}

// cc-run's exit is claude's own status; a seat-record sync that fails is said on stderr, and
// fails a run claude itself finished cleanly (coordinator's decision, Plan 00266 finding 7).
func TestCCRunReturnsClaudesStatusAndSaysAFailedSync(t *testing.T) {
	for _, tc := range []struct {
		claude int
		want   term.ExitCode
	}{{claude: 78, want: term.ExitConfig}, {claude: 0, want: term.ExitFailure}} {
		w := newCC(t)
		w.pool("repo.1+site.host")
		w.holder.holdings = []seat.Holding{holding(t, "cc-s1", "repo.1+site.host")}
		w.syncErr = errors.New("disk full")
		w.fg.exit = execx.Exit{Code: tc.claude}
		if code := w.ccRun("cc-s1", "1@alpha", "false"); code != tc.want || !strings.Contains(w.err.String(), "disk full") {
			t.Fatalf("claude %d: exit %d, want %d: %s", tc.claude, code, tc.want, w.err)
		}
		if !slices.Equal(w.forgot, []string{"cc-s1"}) {
			t.Errorf("claude %d: forgot %q", tc.claude, w.forgot)
		}
	}
}

// (b) SIGHUP or SIGTERM reached cc-run (a killed pane, a reboot): forwarded to the child by
// Foreground, and then the seats are announced and kept, the record left for a restore.
func TestCCRunOnTeamchatKeepsTheSeatsOnASignal(t *testing.T) {
	for _, sig := range []os.Signal{syscall.SIGHUP, syscall.SIGTERM} {
		w := newCC(t)
		w.pool("repo.1+site.host")
		w.holder.holdings = []seat.Holding{holding(t, "cc-s1", "repo.1+site.host")}
		w.fg.exit = execx.Exit{Code: 129, Received: []os.Signal{sig}}
		w.ccRun("cc-s1", "1@alpha", "false")
		if !slices.Equal(w.holder.calls, []string{"announce repo.1+site.host cc-s1"}) || len(w.forgot) != 0 {
			t.Errorf("%v: calls %q, forgot %q", sig, w.holder.calls, w.forgot)
		}
	}
}

// (b, H2) A teamchat launch with no registry session name (cc outside ccy's tmux) is refused
// before anything is taken or started.
func TestCCRunOnTeamchatNeedsASessionName(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("", "1@alpha", "false"); code != term.ExitConfig {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if w.taker.took != nil || len(w.fg.cmds) != 0 || !strings.Contains(w.err.String(), "tmux") {
		t.Errorf("took %+v, started %v, said %q", w.taker.took, w.fg.cmds, w.err)
	}
}

// The kit check, per system: a missing file is 78, naming the play, before any seat is taken.
func TestCCRunRefusesAMissingKit(t *testing.T) {
	for name, c := range map[string]struct{ seats, bus, missing, play string }{
		"teamchat settings": {"1@alpha", "false", "teamchat/kit/current/settings.json", "play-teamchat.yml"},
		"teamchat plugin":   {"1@alpha", "false", "teamchat/kit/current/plugin/teamchat/.claude-plugin/plugin.json", "play-teamchat.yml"},
		"teamchat deny":     {"1@alpha", "false", "cc-teams-settings.json", "play-claude-yolo.yml"},
		"v1 pingbus":        {"1@v1team", "false", "agent-bus/kit/pingbus", "play-agent-bus.yml"},
		"v1 deny, --bus":    {"", "true", "cc-teams-settings.json", "play-claude-yolo.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCC(t)
			w.pool("repo.1+site.host")
			if err := os.Remove(filepath.Join(filepath.Dir(filepath.Dir(w.cc.V1Kit)), c.missing)); err != nil {
				t.Fatal(err)
			}
			run := w.ccRun
			if c.seats != "1@alpha" {
				run = func(session, seats, bus string, _ ...string) term.ExitCode {
					return w.dormantV1(session, "4242", seats, bus)
				}
			}
			if code := run("cc-s1", c.seats, c.bus); code != term.ExitConfig {
				t.Fatalf("exit %d: %s", code, w.err)
			}
			if w.taker.took != nil || w.initArgs != nil || len(w.fg.cmds) != 0 || len(w.exec.Execs()) != 0 || !strings.Contains(w.err.String(), c.play) {
				t.Errorf("took %+v, init %q, said %q", w.taker.took, w.initArgs, w.err)
			}
		})
	}
}

// (c) A list on both systems is system.One's refusal, 64.
func TestCCRunRefusesAMixedList(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha,1@v1team", "false"); code != term.ExitUsage {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if w.taker.took != nil || len(w.fg.cmds) != 0 || len(w.exec.Execs()) != 0 {
		t.Errorf("took %+v, started %v", w.taker.took, w.fg.cmds)
	}
}

// (d) A relaunch of the same session (a restore) hands the store the same session's takes, so
// the store keeps the seats it already holds (L5, TestStoreTakerKeepsTheSeatsTheSessionHolds).
func TestCCRunRelaunchTakesForTheSameSession(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.fg.exit = execx.Exit{Received: []os.Signal{syscall.SIGHUP}}
	var sessions []paths.SessionName
	for range 2 {
		if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK {
			t.Fatalf("exit %d: %s", code, w.err)
		}
		sessions = append(sessions, w.taker.took[0].Session)
	}
	if sessions[0] != sessions[1] || len(w.fg.cmds) != 2 {
		t.Fatalf("sessions %v, started %d", sessions, len(w.fg.cmds))
	}
}

func TestCCRunUsage(t *testing.T) {
	w := newCC(t)
	for _, args := range [][]string{
		{"cc-run"},
		{"cc-run", w.tmp, w.checkout, "s", "1", "1@alpha", "false"},
		{"cc-run", w.tmp, w.checkout, "s", "1", "1@alpha", "maybe", "--"},
		{"cc-run", w.tmp, w.checkout, "s", "x", "1@alpha", "false", "--"},
		{"cc-run", "rel", w.checkout, "s", "1", "1@alpha", "false", "--"},
	} {
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d", args, code)
		}
	}
}
