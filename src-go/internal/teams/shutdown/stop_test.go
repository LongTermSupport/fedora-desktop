package shutdown

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/screen"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sessclose"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/tmuxccy"
)

// recordingCloser stands in for sessclose: it records what it was asked to close and answers.
type recordingCloser struct {
	asked  []sessclose.Target
	answer sessclose.Result
}

func (r *recordingCloser) Close(_ context.Context, targets []sessclose.Target) []sessclose.Result {
	r.asked = append(r.asked, targets...)
	out := make([]sessclose.Result, len(targets))
	for i, t := range targets {
		out[i] = r.answer
		out[i].Name = t.Name
	}
	return out
}

func (r *recordingCloser) Limits() sessclose.Waits { return sessclose.DefaultWaits }

// SD10 (Plan 00191 Task 4.12): shutdown closes its sessions through sessclose, compacting by
// default and not with --no-compact, and reports what sessclose says.
func TestShutdownClosesThroughSessclose(t *testing.T) {
	for _, tc := range []struct {
		args      []string
		noCompact bool
		retire    bool
		preview   string
	}{
		{[]string{"alpha", "--yes"}, false, false, "Each session is compacted (/compact, as if typed) and then sent /exit"},
		{[]string{"alpha", "--yes", "--no-compact"}, true, false, "Each session is sent /exit, as if typed, without compacting. A session in the middle of a turn is given up to " +
			"300 s from the start of the wait to finish it, and is never interrupted while it runs; one never seen busy"},
		{[]string{"--retire", "alpha", "--yes"}, false, true, "Each session's record is removed once it has ended (retired), as End removes it"},
	} {
		m := newMachine(t)
		m.noLxc()
		fake := &recordingCloser{answer: sessclose.Result{Outcome: sessclose.Failed, Note: "its /compact did not complete within 600 s"}}
		m.s.Closer = fake
		if got := m.run(tc.args...); got != term.ExitFailure {
			t.Fatalf("%q: exit %d", tc.args, got)
		}
		if want := []sessclose.Target{{Name: "ccy-proj", NoCompact: tc.noCompact, Retire: tc.retire}}; !slices.Equal(fake.asked, want) {
			t.Fatalf("%q: asked %+v", tc.args, fake.asked)
		}
		if len(m.typedInto("ccy-proj")) != 0 {
			t.Fatalf("%q: shutdown typed itself", tc.args)
		}
		m.errHas(t, tc.preview, "ccy-proj: failed: its /compact did not complete within 600 s", "alpha: 0 exited cleanly, 0 stopped, 1 failed.")
	}
}

// SD10: by default a session with a conversation to compact gets /compact, then /exit.
func TestASessionIsCompactedBeforeItsExit(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.compact = true
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if typed := m.typedInto("ccy-proj"); len(typed) != 2 || !strings.HasPrefix(typed[0], "/compact ") || typed[1] != "/exit" {
		t.Fatalf("typed %q", typed)
	}
	m.errHas(t, "ccy-proj: exited cleanly; record kept; compacted first; seat 1@alpha released")
}

// SD10 (Plan 00257 Q52): a busy session is never interrupted: its turn is waited for, past the
// 30 s prompt bound and within the 300 s turn bound, and it is sent /exit when its prompt is back.
func TestABusySessionIsWaitedForNeverInterrupted(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	s := m.sessions[0]
	s.pane, s.busyLooks = paneBusy, 90
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if s.escapes != 0 || !slices.Equal(m.typedInto("ccy-proj"), []string{"/exit"}) || m.killed() {
		t.Fatalf("escapes %d typed %q killed %v", s.escapes, m.typedInto("ccy-proj"), m.killed())
	}
	m.errHas(t, "ccy-proj: exited cleanly")
}

// SD10, SD12 (Q52): a session still in its turn at the turn bound (300 s) is stopped, never sent
// Escape nor typed into.
func TestABusySessionPastTheBoundIsStopped(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	s := m.sessions[0]
	s.pane = paneBusy
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if s.escapes != 0 || len(m.typedInto("ccy-proj")) != 0 || !m.killed() {
		t.Fatalf("escapes %d typed %q killed %v", s.escapes, m.typedInto("ccy-proj"), m.killed())
	}
	m.errHas(t, "ccy-proj: stopped: a turn was still running after 300 s, so its tmux session was killed")
}

// SD10: unsent text is never typed over, and the session is not stopped.
func TestUnsentTextIsLeftAlone(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].pane = paneTyped
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	if len(m.typedInto("ccy-proj")) != 0 || m.killed() || m.sessions[0].enters != 0 {
		t.Fatal("the session was touched")
	}
	m.errHas(t, "ccy-proj: failed: its input box holds unsent text; attach it (ccy-sessions), send or clear it, and close it again",
		"alpha: 0 exited cleanly, 0 stopped, 1 failed.")
}

// SD10: the completion menu took the Enter: Enter again while /exit stays in the box, up to the
// bound (fedora-desktop#264), then the session fails.
func TestExitLeftInTheBoxIsEnteredAgainUpToTheBound(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	s := m.sessions[0]
	s.ignoreExit = true
	s.afterExit = paneTyped
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	if s.enters != tmuxccy.SubmitEnters {
		t.Fatalf("enters %d, want %d", s.enters, tmuxccy.SubmitEnters)
	}
	m.errHas(t, `the typed text stayed in the input box of ccy-proj after 5 Enters; its box shows "❯ half a thought"; it is still running: attach it (ccy-sessions)`)
}

// SD10a: /exit with a background task running brings up claude's "Background work is running"
// question; the owner asked for the shutdown, so Enter chooses its focused first option, "Exit
// and stop tasks", and the session exits cleanly (host run at fe894347c: it was killed).
func TestTheBackgroundWorkQuestionIsAnsweredExitAndStopTasks(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	s := m.sessions[0]
	s.backgroundWork = paneBackgroundWork
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if m.killed() || s.enters != 2 || !slices.Equal(m.typedInto("ccy-proj"), []string{"/exit"}) {
		t.Fatalf("killed %v enters %d typed %q", m.killed(), s.enters, m.typedInto("ccy-proj"))
	}
	m.errHas(t, "ccy-proj: exited cleanly; record kept; seat 1@alpha released", "alpha: 1 exited cleanly, 0 stopped, 0 failed.")
}

// SD10a: with the cursor on another option nothing is pressed; once the wait is over the
// session is stopped, and the result names the question as the reason.
func TestTheBackgroundWorkQuestionOffExitIsNamedWhenStopped(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	s := m.sessions[0]
	s.backgroundWork = paneBackgroundStay
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if !m.killed() || s.enters != 1 {
		t.Fatalf("killed %v enters %d", m.killed(), s.enters)
	}
	m.errHas(t, `ccy-proj: stopped: it did not end within 60 s of /exit: claude was asking "Background work is running" `+
		`(a background task of the session) with the cursor off "Exit and stop tasks", so its tmux session was killed`)
}

// SD10, SD12: a prompt that never draws is waited for, then the session is stopped.
func TestAPromptThatNeverDrawsIsStopped(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].pane = paneStart
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if len(m.typedInto("ccy-proj")) != 0 || !m.killed() {
		t.Fatal("not stopped untyped")
	}
	m.errHas(t, "ccy-proj: stopped: its prompt was not ready within 30 s, so its tmux session was killed")
}

// SD10: at a launcher question claude is not running: stopped at once.
func TestALauncherQuestionIsStoppedAtOnce(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].pane = paneSSHKey
	m.run("alpha", "--yes")
	if !m.killed() || len(m.sleeps) > 2 {
		t.Fatalf("killed %v sleeps %v", m.killed(), m.sleeps)
	}
	m.errHas(t, "ccy-proj: stopped: it was at the launcher's ssh-key question, so claude was not running")
}

// SD11: claude ended and the launcher asks about compose services: exited, left at the question.
func TestTheComposeQuestionAfterExitIsACleanExit(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].afterExit = paneCompose
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if m.killed() {
		t.Fatal("the compose question was killed")
	}
	m.errHas(t, "ccy-proj: exited cleanly; its launcher asks whether to stop compose services: attach it (ccy-sessions) to answer")
}

// SD11: claude ended and the launcher reported an error: the window is closed.
func TestAnEndedWindowIsClosed(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].afterExit = paneEnded
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if !m.killed() {
		t.Fatal("the window was left")
	}
	m.errHas(t, "ccy-proj: exited cleanly; claude ended and its launcher reported an error, so the window was closed")
}

// A window held after an unattended stop is an ended launcher too: it is closed (its record
// stays, which closing does not change; fedora-desktop#283).
func TestAWindowHeldAfterAnUnattendedStopIsClosed(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].afterExit = "\nccy " + screen.UnattendedStopText + " " + screen.EndedText + "\n"
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	if !m.killed() {
		t.Fatal("the window was left")
	}
}

// SD14: a seat still held after the session ended fails it.
func TestASeatStillHeldFails(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.sessions[0].keepSeat = true
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "ccy-proj: failed: seat 1@alpha is still held 30 s after: something of the session still runs (podman ps)")
}

// SD12, SD13: a pane that cannot be read fails the session and kills nothing: it may hold
// unsent text.
func TestAnUnreadablePaneFailsTheSessionAndKillsNothing(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.OnErr("tmux -L ccy capture-pane", "server exited unexpectedly", 1)
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	if m.killed() || len(m.typedInto("ccy-proj")) != 0 {
		t.Fatal("the session was touched")
	}
	m.errHas(t, "ccy-proj: failed: the screen of ccy-proj could not be read: server exited unexpectedly; nothing was typed or stopped")
}

// SD13: a tmux failure fails that session, with tmux's words.
func TestATmuxFailureFailsTheSession(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.OnErr("tmux -L ccy send-keys", "server exited unexpectedly", 1)
	if got := m.run("alpha", "--yes"); got != term.ExitFailure {
		t.Fatalf("exit %d", got)
	}
	m.errHas(t, "ccy-proj: failed: typing into ccy-proj failed: server exited unexpectedly")
}
