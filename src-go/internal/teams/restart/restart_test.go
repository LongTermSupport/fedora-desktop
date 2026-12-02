package restart

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/screen"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/transcript"
)

// B1: the command line.
func TestArgumentsAreCheckedBeforeAnythingIsRead(t *testing.T) {
	for _, args := range [][]string{{}, {"alpha", "beta"}, {"--force", "alpha"}, {"--yes"}} {
		m := newMachine(t)
		if got := m.run(args...); got != term.ExitUsage {
			t.Fatalf("%q: exit %d, want 64", args, got)
		}
		if !strings.Contains(m.ErrOut.String(), "See ccy-teams --help.") || len(m.Fake.Calls()) != 0 {
			t.Fatalf("%q: stderr %q calls %v", args, m.ErrOut.String(), m.Fake.Calls())
		}
	}
}

func TestHelpPrintsTheUsageAndExitsZero(t *testing.T) {
	m := newMachine(t)
	if got := m.run("--help"); got != term.ExitOK {
		t.Fatalf("exit %d", got)
	}
	for _, want := range []string{"ccy-teams restart <team> [--yes]", "--resume", "LXC", "  0  ", "  1  ", "  64  "} {
		if !strings.Contains(m.Out.String(), want) {
			t.Fatalf("stdout lacks %q: %q", want, m.Out.String())
		}
	}
	if len(m.Fake.Calls()) != 0 {
		t.Fatalf("calls %v", m.Fake.Calls())
	}
}

func TestAnUnknownTeamIsRefused(t *testing.T) {
	m := newMachine(t)
	if got := m.run("omega", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "ERROR: there is no team omega on this machine; ccy-teams --list shows the teams.")
}

// B3, B4, B9: a running ccy member is restarted in place through its supervisor, by a request
// that says why; the LXC member is left out and named, which is not a failure.
func TestARunningCcySessionIsRestartedInPlaceAndTheLxcMemberLeftOut(t *testing.T) {
	m := newMachine(t)
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t,
		"Team alpha: 1 session to restart.",
		"  ccy-proj   seat 1 (proj.1+local.podman) in ~/proj: running, so it restarts in place at its next idle moment, resuming its conversation in a fresh container",
		"Left out:",
		"  proj.box+role.lxc   an LXC container's agent: restart it inside its container",
		"✓ ccy-proj: restarted in place, resuming its conversation; seat 1@alpha held",
		"- proj.box+role.lxc: left out: an LXC container's agent: restart it inside its container",
		"alpha: 1 restarted, 0 failed, 0 left as they are; 1 member left out.",
	)
	if m.find("ccy-proj").container == "c1" {
		t.Fatal("the session was not restarted")
	}
	body, err := os.ReadFile(filepath.Join(m.dir("ccy-proj"), membership.RelaunchFile))
	if err != nil || !strings.Contains(string(body), `"why":"restart"`) || !strings.Contains(string(body), `"generation":3`) {
		t.Fatalf("the request %q %v", body, err)
	}
	if len(m.started) != 0 {
		t.Fatalf("a running session was started again: %q", m.started)
	}
}

// B7: a restart in place not done in time withdraws its request, so it does not restart later
// unasked, and fails.
func TestARestartInPlaceNotDoneInTimeIsWithdrawnAndFails(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.find("ccy-proj").supervised = false
	start := m.now
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	if waited := m.now.Sub(start); waited < 300*time.Second || waited > 302*time.Second {
		t.Fatalf("waited %v, want 300 s", waited)
	}
	m.errHas(t, "✗ ccy-proj: not restarted within 300 s: it may be busy, or its supervisor does not take plugins; the request is withdrawn",
		"alpha: 0 restarted, 1 failed, 0 left as they are.")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("the request stays: %v %v", pending, err)
	}
}

// A first join's relaunch already pending is not overwritten, and not withdrawn: it is that
// join's (Fable).
func TestAFirstJoinsRelaunchIsNeitherOverwrittenNorWithdrawn(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.find("ccy-proj").supervised = false
	if err := membership.WriteRelaunch(m.dir("ccy-proj"), 3, m.now); err != nil {
		t.Fatal(err)
	}
	m.run("alpha", "--yes")
	body, err := os.ReadFile(filepath.Join(m.dir("ccy-proj"), membership.RelaunchFile))
	if err != nil || strings.Contains(string(body), "why") {
		t.Fatalf("the first join's request %q %v", body, err)
	}
	m.errHas(t, "✗ ccy-proj: not restarted within 300 s", "its relaunch for a team join is still pending and stays")
}

// D9, B5: a running cc session is left running and named, not a failure.
func TestARunningCcSessionIsLeftRunning(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.withDev(&session{name: "cc-two", prefix: "cc", seat: "dev", live: true})
	m.converse("cc-two", "cc")
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t,
		"- cc-two: left running: a cc session has no supervisor to restart it; /exit it, then run ccy-teams restart alpha again to start it",
		"alpha: 1 restarted, 0 failed, 1 left as it is; 1 member left out.",
	)
	if _, err := os.Lstat(filepath.Join(membership.DirOf(m.runtime, "cc", "cc-two"), membership.RelaunchFile)); err == nil {
		t.Fatal("a cc session was asked to relaunch")
	}
}

// B6: a stopped session is started as a restore starts it, resuming its recorded
// conversation by id, and is done when its seat is held.
func TestAStoppedSessionIsStartedResumingItsConversation(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.stop(m.find("ccy-proj"))
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	id := conversationOf("ccy-proj")
	want := "env CCY_SESSION_RESTORE=1 /x/ccy --teams 1@alpha --supervise --resume " + id
	if !slices.Equal(m.started, []string{want}) {
		t.Fatalf("started %q, want %q", m.started, want)
	}
	m.errHas(t,
		"  ccy-proj   seat 1 (proj.1+local.podman) in ~/proj: stopped, so it is started, resuming conversation "+id,
		"✓ ccy-proj: started, resuming conversation "+id+"; seat 1@alpha held",
	)
}

// Plan 00266 Task A.4: a stopped session is started by the fixed table's launcher for its
// prefix, never by the launcher= path its record holds (a file any process of the user writes).
func TestAStoppedSessionIsStartedByTheTablesLauncherNotItsRecordedPath(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.stop(m.find("ccy-proj"))
	teamtest.MustWrite(m.t, filepath.Join(m.Root, "home/.local/state/ccy/sessions", "ccy-proj"),
		"ccy-session-record 1\nname=ccy-proj\ndir="+m.Checkout()+"\nlauncher=/tmp/planted\nprefix=ccy\nrestore=yes\n"+
			"arg=--teams\narg=1@alpha\n")
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	want := "env CCY_SESSION_RESTORE=1 /x/ccy --teams 1@alpha --supervise --resume " + conversationOf("ccy-proj")
	if !slices.Equal(m.started, []string{want}) {
		t.Fatalf("started %q, want %q", m.started, want)
	}
}

// Plan 00266 Task A.5: a stopped session whose record holds a word no launch records is not
// started; the restart names the word.
func TestAStoppedSessionWithARefusedWordIsNotStarted(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.stop(m.find("ccy-proj"))
	teamtest.MustWrite(m.t, filepath.Join(m.Root, "home/.local/state/ccy/sessions", "ccy-proj"),
		"ccy-session-record 1\nname=ccy-proj\ndir="+m.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\n"+
			"arg=--teams\narg=1@alpha\narg=--remove-network\n")
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d, want 1\n%s", got, m.ErrOut.String())
	}
	if len(m.started) != 0 {
		t.Fatalf("started %q, want nothing", m.started)
	}
	m.errHas(t, "its recorded arguments hold '--remove-network'")
}

// A team restart acts on agent-bus teams only (a v2 team is refused, below), so a session of
// one resumes v1's record: a teamchat record left in the seat store under the same session name
// is another session's and is never read (Plan 00209 DESIGN-host-cc-v2.md section 4).
func TestAStoppedSessionResumesItsV1RecordNotASeatStoreRecordOfItsName(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.stop(m.find("ccy-proj"))
	stray := "11111111-2222-4333-8444-555555555555"
	teamtest.MustWrite(m.t, filepath.Join(m.Env["HOME"], ".local/state/teamchat/seats/sessions/ccy-proj/conversation.json"),
		`{"v":1,"run":"0123456789abcdef","session_id":"`+stray+`","source":"startup","written_ms":1}`)
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	want := "env CCY_SESSION_RESTORE=1 /x/ccy --teams 1@alpha --supervise --resume " + conversationOf("ccy-proj")
	if !slices.Equal(m.started, []string{want}) {
		t.Fatalf("started %q, want %q", m.started, want)
	}
}

// B6 with fedora-desktop#270: started as a restore starts a record, so a record provisioning
// marked fresh-if-no-conversation whose session never took a turn (its conversation recorded,
// no transcript) is started fresh, with no --resume, as the boot restore starts it.
func TestAStoppedMarkedSessionThatNeverTookATurnIsStartedFresh(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.stop(m.find("ccy-proj"))
	teamtest.MustWrite(m.t, filepath.Join(m.Root, "home/.local/state/ccy/sessions", "ccy-proj"),
		"ccy-session-record 1\nname=ccy-proj\ndir="+m.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\n"+
			"fresh-if-no-conversation=yes\narg=--teams\narg=1@alpha\n")
	tdir, err := transcript.Dir("ccy", m.Checkout(), conversation.ClaudeHome(m.Host.Getenv))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(tdir, conversationOf("ccy-proj")+".jsonl")); err != nil {
		t.Fatal(err)
	}
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	// --fresh: a plain seated launch resumes the seats' recorded conversation (issue 417).
	want := "env CCY_SESSION_RESTORE=1 /x/ccy --teams 1@alpha --supervise --fresh"
	if !slices.Equal(m.started, []string{want}) {
		t.Fatalf("started %q, want %q", m.started, want)
	}
	m.errHas(t,
		"  ccy-proj   seat 1 (proj.1+local.podman) in ~/proj: stopped, so it is started fresh (its record is marked fresh-if-no-conversation, and it has no conversation to resume)",
		"✓ ccy-proj: started fresh; seat 1@alpha held",
	)
}

// B6, D10: no recorded conversation is a failure, named, and nothing is started; the other
// sessions go on.
func TestAStoppedSessionWithNoRecordedConversationIsNotStarted(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.withDev(&session{name: "ccy-two", prefix: "ccy", seat: "dev", container: "d1", supervised: true})
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	if len(m.started) != 0 {
		t.Fatalf("started %q", m.started)
	}
	m.errHas(t,
		"✗ ccy-two: no conversation is recorded",
		"resume it by hand: ccy --resume in "+m.Checkout(),
		"✓ ccy-proj: restarted in place",
		"alpha: 1 restarted, 1 failed, 0 left as they are; 1 member left out.",
	)
}

// B7: a started session whose seat is not held in time fails, with where to look: its pane is
// read (restore.Judge) to say whether it waits at a question ccy knows.
func TestAStartedSessionNotHoldingItsSeatInTimeFails(t *testing.T) {
	for _, c := range []struct{ pane, want string }{
		{"Building the image...\n", "✗ ccy-proj: started, but seat 1@alpha is not held 180 s after, and its screen shows no question ccy knows; attach it (ccy-sessions)"},
		{"Found previous launch configuration\nUse same configuration? [Y/n] \n\n", "✗ ccy-proj: started, but seat 1@alpha is not held 180 s after: it is waiting at the question quick-launch; attach it (ccy-sessions)"},
	} {
		m := newMachine(t)
		m.noLxc()
		s := m.find("ccy-proj")
		m.stop(s)
		s.holdsOnStart, s.pane = false, c.pane
		start := m.now
		if got := m.run("alpha", "--yes"); got != term.ExitFailure {
			t.Fatalf("exit %d", got)
		}
		if waited := m.now.Sub(start); waited < 180*time.Second || waited > 182*time.Second {
			t.Fatalf("waited %v, want 180 s", waited)
		}
		m.errHas(t, c.want)
	}
}

// fedora-desktop#284: a started session whose launcher stopped where nobody could answer is held
// on the trampoline's line with its record kept; restart says so at once, with the reason its
// launcher wrote (NOT-STARTED <reason>, as verify-restore says it), not "waiting at a question".
// A launcher that returned is said to have exited.
func TestAStartedSessionThatWasRefusedIsSaidToHaveNotStarted(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	s := m.find("ccy-proj")
	m.stop(s)
	s.holdsOnStart = false
	s.pane = "ERROR: the token is used up\n\nccy " + screen.UnattendedStopText + " " + screen.EndedText + "\n"
	teamtest.MustWrite(t, registry.StopFile(filepath.Join(m.Root, "home/.local/state/ccy/sessions"), "ccy-proj"),
		"token-used-up its token work has no usage left: check again once it clears\n")
	start := m.now
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	if waited := m.now.Sub(start); waited > 2*time.Second {
		t.Fatalf("waited %v for a refusal its pane already showed", waited)
	}
	m.errHas(t, "✗ ccy-proj: started, but it did not start: NOT-STARTED token-used-up: its token work has no usage left: check again once it clears; its record is kept")
	m.errLacks(t, "question")

	m = newMachine(t)
	m.noLxc()
	s = m.find("ccy-proj")
	m.stop(s)
	s.holdsOnStart = false
	s.pane = "ccy exited with status 1. " + screen.EndedText + "\n"
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "✗ ccy-proj: started, but its launcher exited before taking seat 1@alpha (DEAD launcher-exited); attach it to read why (ccy-sessions)")

	m = newMachine(t)
	m.noLxc()
	s = m.find("ccy-proj")
	m.stop(s)
	s.holdsOnStart, s.paneGone = false, true
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "✗ ccy-proj: started, but the screen of ccy-proj could not be read")
}

// A ccy session without the supervisor cannot be restarted in place.
func TestARunningCcySessionWithoutTheSupervisorFails(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-proj", "ccy", "1@alpha\narg=--no-supervise")
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "✗ ccy-proj: it runs without the ccy supervisor (--no-supervise, or its checkout ships none), which is what restarts it in place; /exit it, then run ccy-teams restart alpha again to start it")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("a request was written: %v %v", pending, err)
	}
}

// lts-agentic-ccy#64: a record that says neither --supervise nor --no-supervise, in a checkout
// that ships no supervisor, runs unsupervised, so it cannot be restarted in place either.
func TestARunningCcySessionInACheckoutWithNoSupervisorFails(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	if err := os.Remove(filepath.Join(m.Checkout(), registry.SupervisorPath)); err != nil {
		t.Fatal(err)
	}
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "✗ ccy-proj: it runs without the ccy supervisor (--no-supervise, or its checkout ships none), which is what restarts it in place")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("a request was written: %v %v", pending, err)
	}
}

// lts-agentic-ccy#64: a record whose checkout cannot be looked in (its path is a file) is refused
// by name, saying whether it is supervised could not be told, never taken for either answer.
func TestARunningCcySessionWhoseCheckoutCannotBeLookedInFails(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	notDir := filepath.Join(m.Root, "a-file-not-a-checkout")
	teamtest.MustWrite(t, notDir, "a file\n")
	teamtest.MustWrite(t, filepath.Join(m.Root, "home/.local/state/ccy/sessions", "ccy-proj"),
		"ccy-session-record 1\nname=ccy-proj\ndir="+notDir+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\narg=--teams\narg=1@alpha\n")
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "whether it runs under the ccy supervisor could not be told: ", "it is not a directory")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("a request was written: %v %v", pending, err)
	}
}

// Register R51: a running session the shared lookup finds on teamchat (no v1 membership, a v2
// desired.json) is refused by name: restart in place is agent-bus's supervisor request, so it
// is never written into a v1 directory the session does not read. One with neither says so.
func TestARunningSessionOnTeamchatIsRefusedByName(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	if err := os.RemoveAll(m.dir("ccy-proj")); err != nil {
		t.Fatal(err)
	}
	m.r.Lookup = hot.Lookup{Teamchat: func(checkout, session string) (hot.TeamchatSeats, bool, error) {
		if session != "ccy-proj" {
			t.Errorf("opened %s in %s", session, checkout)
		}
		return nil, true, nil
	}}
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "✗ ccy-proj: it runs on teamchat (v2), and ccy-teams restart restarts only agent-bus (v1) sessions in place; "+
		"/exit it, then run ccy-teams restart alpha again to start it")
	if _, err := os.Stat(m.dir("ccy-proj")); !os.IsNotExist(err) {
		t.Fatalf("a v1 membership directory was made: %v", err)
	}

	m = newMachine(t)
	m.noLxc()
	if err := os.RemoveAll(m.dir("ccy-proj")); err != nil {
		t.Fatal(err)
	}
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("neither: exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "✗ ccy-proj: its supervisor cannot be asked: it has no agent-bus membership ("+m.dir("ccy-proj")+")")

	m = newMachine(t)
	m.noLxc()
	if err := os.RemoveAll(m.dir("ccy-proj")); err != nil {
		t.Fatal(err)
	}
	m.r.Lookup = hot.Lookup{Teamchat: func(string, string) (hot.TeamchatSeats, bool, error) {
		return nil, false, errors.New("HOME is not set")
	}}
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("unreadable: exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "✗ ccy-proj: its supervisor cannot be asked: HOME is not set")
}

// A session whose container is stopped is offline (CLAUDE/AgentNotes.md): named and left as it
// is, never a failure, and the owner is not told to start it.
func TestASessionWhoseContainerIsStoppedIsOfflineNotAFailure(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].containerGone = true
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t,
		"- ccy-proj: offline: its container is stopped (its tmux session is still open), so there is nothing to restart in place; ccy-sessions ends the leftover tmux session",
		"alpha: 0 restarted, 0 failed, 1 left as it is.",
	)
	m.errLacks(t, "to start it")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("a request was written: %v %v", pending, err)
	}
}

// B3: a seat no session record names has nothing to restart.
func TestASeatNoRecordNamesIsLeftOut(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	if err := os.Remove(filepath.Join(m.Root, "home/.local/state/ccy/sessions/ccy-proj")); err != nil {
		t.Fatal(err)
	}
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "proj.1+local.podman", "nothing recorded to restart; Start a ccy session in alpha")
	m.errLacks(t, "Restart 1 session")
}

// B8: the question is asked, default no; a no restarts nothing.
func TestTheQuestionDefaultsToNoAndANoRestartsNothing(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	c := m.interactive("|EXIT")
	if got := m.run("alpha"); got != term.ExitOK {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "Nothing was restarted.")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("a request was written after a no: %v %v", pending, err)
	}
	args := strings.Join(c.Script.FzfArgs[0], " ")
	if !strings.Contains(args, "Restart 1 session of alpha?") || !slices.Contains(c.Script.Rows[0], "Yes, restart 1 session") {
		t.Fatalf("question %q rows %q", args, c.Script.Rows[0])
	}
	c.Script.HeadingAt(0, "Teams › alpha › Restart\nteam alpha · 1 session to restart")
}

// B8: with no terminal, --yes is the only confirmation.
func TestNoTerminalNeedsYes(t *testing.T) {
	m := newMachine(t)
	if got := m.run("alpha"); got != term.ExitUsage {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "confirm it with --yes when there is no terminal")
	if pending, err := membership.RelaunchPending(m.dir("ccy-proj")); err != nil || pending {
		t.Fatalf("a request was written: %v %v", pending, err)
	}
}

// B11: local only. Nothing but tmux, podman and the reads the table makes.
func TestNothingGoesOnTheBus(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.run("alpha", "--yes")
	for _, c := range m.Fake.Calls() {
		line := c.Line()
		switch {
		case c.Name == "tmux", c.Name == "systemctl", c.Name == "git", c.Name == "env", c.Name == "podman",
			c.Name == "systemd-run", c.Name == "systemd-escape",
			strings.HasPrefix(line, teamtest.SudoBus+"list "),
			strings.HasPrefix(line, teamtest.SudoBus+"human devices "),
			line == "sudo -k":
		default:
			t.Fatalf("a restart ran %q", line)
		}
	}
}

// No v1 flow acts on a v2 (teamchat) team: it is refused by what it is, naming what reaches it.
func TestAV2TeamIsRefusedByWhatItIs(t *testing.T) {
	m := newMachine(t)
	m.WriteV2Status(t, teamtest.V2Team, true)
	m.On("systemctl is-active teamchat-server@"+teamtest.V2Team+".service", "active\n", 0)
	if got := m.run(teamtest.V2Team, "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "ERROR: ops is a v2 (teamchat) team, and this acts on agent-bus (v1) teams only; "+
		"ccy-teams shutdown ops closes the team's sessions on this machine (its ccy seats and its LXC seats), "+
		"and ccy-sessions wind-down winds down all of this machine's sessions.")
}
