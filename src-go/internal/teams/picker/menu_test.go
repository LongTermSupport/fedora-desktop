package picker

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/systemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamtest"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// menuRows are the rows of the menu (the second fzf call, after the list), without the Back row.
func (h rig) menuRows() []string {
	rows := h.Script.Rows[1]
	shown := make([]string, len(rows)-1)
	for i, row := range rows[:len(rows)-1] {
		shown[i] = strings.SplitN(row, "\t", 2)[0]
	}
	return shown
}

func TestEnterOnAPersonWhoHasNeverSignedInOffersSigningInFirst(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|owner", "|ABORT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	rows := h.menuRows()
	if len(rows) == 0 || rows[0] != "Sign in: set a password (shown once)" {
		t.Fatalf("menu %q", rows)
	}
	if !slices.Contains(rows, "Open alpha in Element") {
		t.Fatalf("menu %q", rows)
	}
	h.Script.HeadingAt(1, "Teams › alpha › owner\nhuman owner in team alpha · in room")
	if last := h.Script.Rows[1][len(h.Script.Rows[1])-1]; last != "Back to the list" {
		t.Fatalf("the menu ends with %q", last)
	}
	if h.Fake.Called(teamtest.SudoBus + "human password") {
		t.Fatal("Esc in the menu changes nothing")
	}
}

func TestEnterOnAPersonWithSessionsOffersElementFirstAndNamesWhatAPasswordEnds(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|guest", "|ABORT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	rows := h.menuRows()
	want := []string{
		"Open alpha in Element",
		"New password — signs out guest's 2 sessions on the homeserver",
	}
	if len(rows) < 2 || !slices.Equal(rows[:2], want) {
		t.Fatalf("menu %q", rows)
	}
}

func TestATeamsMenuHeaderShowsItsWholeDescription(t *testing.T) {
	h := newRig(t)
	long := "Coordinates the release of every example service across all regions"
	h.WriteHostVars(t, teamtest.HostVarsAlpha+"    description: \""+long+"\"\n")
	h.Script.Fzf = []string{"|Coordinates the release", "|ABORT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.HeaderOf(1), "What to do with team alpha:") || !strings.Contains(h.HeaderOf(1), long) {
		t.Fatalf("header %q", h.HeaderOf(1))
	}
	h.Script.HeadingAt(1, "Teams › alpha\nteam alpha · up")
}

func TestATeamsMenuOpensEveryTeamInElement(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|alpha", "|Open every team in Element", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if rows := h.menuRows(); !slices.Contains(rows, "Open every team in Element, a window each") {
		t.Fatalf("menu %q", rows)
	}
	if !strings.Contains(h.ErrOut.String(), "alpha has no Element profile on this desktop yet") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

// Plan 00254 Task 6.2: the menu names the client the team opens in.
func TestATeamsMenuNamesTheClientItOpensIn(t *testing.T) {
	h := newRig(t)
	h.WriteHostVars(t, teamtest.HostVarsAlpha+"agent_bus_matrix_client: lightning\n")
	h.Script.Fzf = []string{"|alpha", "|Open every team in Lightning", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	rows := h.menuRows()
	if !slices.Contains(rows, "Open alpha in Lightning") || !slices.Contains(rows, "Open every team in Lightning, a window each") {
		t.Fatalf("menu %q", rows)
	}
	if !strings.Contains(h.ErrOut.String(), "alpha has no Lightning instance on this desktop yet") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

// closeAlpha and compactAlpha are alpha's row's two lines that act on every session of the team
// (Plan 00257 SPEC-team-close D1, Q52): what each does, in its name.
const (
	closeAlpha   = "Close every session of alpha (compact, then exit)"
	compactAlpha = "Compact every session of alpha (stays open)"
)

// SPEC-shutdown.md SD2: a team row's menu shuts the team's sessions down, after a question
// whose default is No.
func TestATeamsMenuShutsItsSessionsDown(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|alpha", "|" + closeAlpha, "|EXIT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if rows := h.menuRows(); !slices.Contains(rows, closeAlpha) {
		t.Fatalf("menu %q", rows)
	}
	for _, want := range []string{"Team alpha: 1 session to shut down.", "Nothing was shut down.", "Press Enter to go back to the list."} {
		if !strings.Contains(h.ErrOut.String(), want) {
			t.Fatalf("stderr lacks %q: %s", want, h.ErrOut.String())
		}
	}
	if h.Fake.Called("tmux -L ccy send-keys") {
		t.Fatal("something was typed after a no")
	}
}

// Plan 00203 SPEC-team-add-and-restart B1: a team row's menu restarts the team's desktop
// sessions, a visible line with no key, among the lines that end things (just before Close);
// it asks first, default No.
func TestATeamsMenuRestartsItsDesktopSessions(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, board.NoDescription))
	at := index(t, labels, "Restart the team's desktop sessions")
	if shutdown := index(t, labels, closeAlpha); at+1 != shutdown {
		t.Fatalf("restart comes just before Close: %q", labels)
	}
	checkOrder(t, "team menu", labels)
	h.Env["XDG_RUNTIME_DIR"] = filepath.Join(h.Root, "run")
	desired := membership.Desired{
		V: 1, Session: "ccy-proj", Kind: "ccy", Checkout: h.Checkout(), Generation: 1, WrittenMS: 1,
		Seats: []membership.Seat{{Team: "alpha", Seat: "1"}}, Farewell: []membership.Farewell{},
	}
	if err := membership.Write(membership.DirOf(h.Env["XDG_RUNTIME_DIR"], "ccy", "ccy-proj"), desired); err != nil {
		t.Fatal(err)
	}
	// A session whose record says neither --supervise nor --no-supervise is restarted in place
	// only where its checkout ships the supervisor (lts-agentic-ccy#64).
	supervisorDir := filepath.Join(h.Checkout(), ".claude", "ccy")
	if err := os.MkdirAll(supervisorDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(supervisorDir, "claude-supervise.py"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.Script.Fzf = []string{"|alpha", "|Restart the team's desktop sessions", "|EXIT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	// alpha is an agent-bus (v1) team: its restart is refused since the v1 deactivation.
	for _, want := range []string{"restarting an agent-bus team's sessions", "agent-bus (v1) teams are deactivated", "Press Enter to go back to the list."} {
		if !strings.Contains(h.ErrOut.String(), want) {
			t.Fatalf("stderr lacks %q: %s", want, h.ErrOut.String())
		}
	}
}

// Plan 00203 SPEC-team-wind-down.md W12: a team row's menu winds its sessions down, a visible
// line with no key, after Update and before the lines that end sessions, never first; it asks
// first, default No.
func TestATeamsMenuWindsItsSessionsDown(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, board.NoDescription))
	at := index(t, labels, compactAlpha)
	if update := index(t, labels, "Update every team that is out of date or not built"); at != update+1 {
		t.Fatalf("wind down follows Update: %q", labels)
	}
	if restart := index(t, labels, "Restart the team's desktop sessions"); at > restart || at == 0 {
		t.Fatalf("wind down comes before Restart and is not first: %q", labels)
	}
	checkOrder(t, "team menu", labels)
	h.Script.Fzf = []string{"|alpha", "|" + compactAlpha, "|EXIT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	for _, want := range []string{"Team alpha: 1 session to wind down.", "Nothing was wound down.", "Press Enter to go back to the list."} {
		if !strings.Contains(h.ErrOut.String(), want) {
			t.Fatalf("stderr lacks %q: %s", want, h.ErrOut.String())
		}
	}
}

// SPEC-many-teams.md S-F1: a team row's menu has one visible "Edit settings" choice (no key),
// which opens the team's settings screen.
// alpha is an agent-bus (v1) team: Edit settings is listed but refused, since saving would apply
// the team with play-agent-bus.yml; no settings screen is drawn and no play runs.
func TestAV1TeamsMenuRefusesItsSettings(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|alpha", "|Edit settings", "|EXIT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if rows := h.menuRows(); !slices.Contains(rows, "Edit settings") {
		t.Fatalf("menu %q", rows)
	}
	for _, want := range []string{"changing an agent-bus team's settings", "agent-bus (v1) teams are deactivated"} {
		if !strings.Contains(h.ErrOut.String(), want) {
			t.Fatalf("stderr lacks %q: %s", want, h.ErrOut.String())
		}
	}
	for _, a := range h.Script.FzfArgs[2] {
		if a == "--border-label= Team alpha › Settings " {
			t.Fatal("the settings screen was shown")
		}
	}
	if h.plays() != 0 {
		t.Fatal("a play ran")
	}
}

func TestEscInTheMenuGoesBackToTheListAndNothingIsAsked(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|guest", "|ABORT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if len(h.Script.Rows) != 3 {
		t.Fatalf("list, menu, list again: drawn %d times", len(h.Script.Rows))
	}
	if strings.Contains(h.ErrOut.String(), "Press Enter") {
		t.Fatalf("nothing was done, so nothing is held on screen: %q", h.ErrOut.String())
	}
}

func TestOpeningElementFromTheMenuStartsItApartAndKeepsTheBoard(t *testing.T) {
	h := newRig(t)
	teamtest.MustWrite(t, h.o.ElementLauncher("alpha"), "[Desktop Entry]\n")
	h.On("systemd-run", "", 0)
	h.On(teamtest.SudoBus+"human devices alpha owner", "DEVICE\ta\t-\n", 0)
	h.Script.Fzf = []string{"|guest", "|Open alpha in Element", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !h.Fake.Called("systemd-run") {
		t.Fatal("Element was not started")
	}
	if len(h.Script.Rows) != 3 {
		t.Fatalf("the board is drawn again once Element has started: %d draws", len(h.Script.Rows))
	}
	if !strings.Contains(h.ErrOut.String(), "Element is starting; its own messages go to ") {
		t.Fatalf("stderr %q", h.ErrOut.String())
	}
}

func TestNewPasswordFromTheMenuAsksFirstAndDefaultsToNo(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|guest", "|New password", "|EXIT", "|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	if !strings.Contains(h.HeaderOf(2), "This signs out guest's 2 sessions on the homeserver.") ||
		!slices.Contains(h.Script.FzfArgs[2], "--bind=start:last") {
		t.Fatalf("header %q", h.HeaderOf(2))
	}
	if h.Fake.Called(teamtest.SudoBus + "human password") {
		t.Fatal("declined, so no password was set")
	}
}

func TestEveryActionIsAMenuLineOfTheRowsItActsOn(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	seen := map[string]bool{}
	for _, row := range r.snap.Rows {
		ids := map[string]bool{}
		for _, a := range r.actionsFor(row) {
			ids[a.id] = true
			seen[a.id] = true
			if a.label == "" || a.short == "" {
				t.Fatalf("an action with no words: %+v", a)
			}
		}
		if !ids[actElement] || !ids[actNew] || !ids[actHelp] {
			t.Fatalf("every row can open Element, start a session and show help: %s %v", row.Member, ids)
		}
	}
	for _, id := range []string{actNew, actRestore, actRemove, actElement, actPassword, actUpdate, actHelp} {
		if !seen[id] {
			t.Fatalf("%s is in no row's menu", id)
		}
	}
	team := h.row(t, r.snap, board.NoDescription)
	if labels := h.labels(r, team); !slices.Contains(labels, "Take alpha down") {
		t.Fatalf("team menu %q", labels)
	}
	seat := h.row(t, r.snap, "dev")
	if !slices.Contains(h.labels(r, seat), "Attach this terminal to the seat's session: unavailable, it has no running session") {
		t.Fatalf("seat menu %q", h.labels(r, seat))
	}
}

// Attach says why it cannot be done in the cases seats.AttachSeat refuses, and is plain where it
// can be done.
func TestAttachOnASeatSaysWhyItCannotBeDone(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	row := h.row(t, r.snap, "dev")
	attach := func() string { return h.labels(r, row)[0] }
	r.snap.Live[row.Session] = 0
	if got := attach(); got != "Attach this terminal to the seat's session" {
		t.Fatalf("a running seat: %q", got)
	}
	r.snap.Live[row.Session] = 1
	if got := attach(); got != "Attach this terminal to the seat's session: unavailable, it is open in another terminal (ccy-sessions takes it over)" {
		t.Fatalf("open elsewhere: %q", got)
	}
	row.Dir = "-"
	if got := attach(); got != "Attach this terminal to the seat's session: unavailable, its checkout is not known here" {
		t.Fatalf("no checkout: %q", got)
	}
}

func TestStartingASessionInATeamWhoseHomeserverIsNotUpSaysSo(t *testing.T) {
	h := newRig(t)
	h.inProject()
	r := h.run1(t)
	if r.snap.StateOf("alpha") != systemd.HomeserverUp {
		t.Fatalf("alpha starts %q", r.snap.StateOf("alpha"))
	}
	for i, row := range r.snap.Rows {
		if row.Kind == board.KindTeam && row.Team == "alpha" {
			r.snap.Rows[i].State = "failed"
		}
	}
	line, ok := startLine(h.labels(r, h.row(t, r.snap, "owner")))
	if !ok || line != "Start a ccy session in alpha: unavailable, alpha's homeserver is not up" {
		t.Fatalf("start line %q", line)
	}
}

// A deferred LXC member (SPEC-lxc-stopped-members.md L10) was never joined, so it has no handle
// and nothing to park; its menu still starts a session and opens Element.
func TestADeferredLxcRowOffersNoParking(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	row := board.Row{
		Team: "alpha", Member: "agent@container-c", Kind: "lxc", State: "deferred", Applied: "-", Session: "-",
		Restore: "-", Where: "deferred: LXC container container-c is STOPPED: start it", Handle: "-", Dir: "-",
	}
	labels := h.labels(r, row)
	for _, l := range labels {
		if strings.HasPrefix(l, "Park ") || strings.Contains(l, "coordinator") || strings.Contains(l, "worker") {
			t.Fatalf("menu %q", labels)
		}
	}
	for _, a := range r.actionsFor(row) {
		if a.id == actCoordinator || a.id == actDemote {
			t.Fatalf("menu offers role action %q", a.ui().Line())
		}
	}
	if !slices.Contains(labels, "Open alpha in Element") {
		t.Fatalf("menu %q", labels)
	}
}

func TestASeatWithNoHandleYetOffersNoRoleButCanBeRemoved(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	row := board.Row{
		Team: "alpha", Member: "s1", Kind: board.KindCcy, State: "joined", Applied: "-", Session: "-",
		Restore: "-", Where: "-", Handle: "", Dir: "/srv/proj",
	}
	var removes int
	for _, a := range r.actionsFor(row) {
		switch a.id {
		case actCoordinator, actDemote:
			t.Fatalf("menu offers role action %q", a.ui().Line())
		case actRemove:
			removes++
			if !strings.HasPrefix(a.ui().Line(), "Remove seat ") {
				t.Fatalf("remove line %q", a.ui().Line())
			}
		}
	}
	if removes != 1 {
		t.Fatalf("menu %q", h.labels(r, row))
	}
}

// startLine is the menu line of every row that starts a session in team, in words.
func startLine(rows []string) (string, bool) {
	at := slices.IndexFunc(rows, func(l string) bool { return strings.HasPrefix(l, "Start a ccy session in ") })
	if at < 0 {
		return "", false
	}
	return rows[at], true
}

// Outside a project the board says a new session is unavailable, so no menu may offer it as if it ran:
// the team menu and the person menu (the host agent's report) say why, as the header does.
func TestOutsideAProjectTheTeamAndPersonMenusSayStartingASessionIsUnavailable(t *testing.T) {
	why := "is not a project folder (no git repository)"
	for _, row := range []string{"alpha", "owner"} {
		t.Run(row, func(t *testing.T) {
			h := newRig(t)
			h.Script.Fzf = []string{"|" + row, "|ABORT", "|ABORT"}
			if code := h.run(); code != term.ExitOK {
				t.Fatalf("exit %d: %s", code, h.ErrOut.String())
			}
			line, ok := startLine(h.menuRows())
			want := "Start a ccy session in alpha: unavailable, " + h.Root + " " + why
			if !ok || line != want {
				t.Fatalf("start line %q,\nwant %q (menu %q)", line, want, h.menuRows())
			}
			if !strings.Contains(h.HeaderOf(0), "start a session: unavailable") {
				t.Fatalf("the row's footer still offers a new session: %q", h.HeaderOf(0))
			}
		})
	}
}

// Every row's menu agrees with the header, whatever kind the row is.
func TestOutsideAProjectNoRowsMenuOffersStartingASessionInThisFolder(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	for _, row := range r.snap.Rows {
		if line, ok := startLine(h.labels(r, row)); ok && !strings.Contains(line, ": unavailable, ") {
			t.Errorf("%s %s offers %q outside a project", row.Kind, row.Member, line)
		}
	}
}

func TestInAContainersCheckoutTheMenuSaysWhyASessionCannotStartThere(t *testing.T) {
	h := newRig(t)
	top := h.InLxcCheckout()
	r := h.run1(t)
	line, ok := startLine(h.labels(r, h.row(t, r.snap, "owner")))
	if !ok || !strings.Contains(line, ": unavailable, "+top+" is LXC container "+teamtest.LxcContainer+"'s checkout") {
		t.Fatalf("start line %q", line)
	}
}

func TestInAProjectTheMenusOfferStartingASessionInThisFolder(t *testing.T) {
	h := newRig(t)
	h.inProject()
	r := h.run1(t)
	for _, row := range r.snap.Rows {
		if line, ok := startLine(h.labels(r, row)); ok && line != "Start a ccy session in "+row.Team+", in this folder" {
			t.Errorf("%s %s: %q", row.Kind, row.Member, line)
		}
	}
}

// labels are the menu lines of row.
func (h rig) labels(r *run, row board.Row) []string {
	acts := r.actionsFor(row)
	out := make([]string, len(acts))
	for i, a := range acts {
		out[i] = a.ui().Line()
	}
	return out
}

func TestTheFooterFollowsTheRowUnderTheCursorInWords(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|ABORT"}
	if code := h.run(); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
	args := h.Script.FzfArgs[0]
	i := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "--bind=focus:transform-header^") })
	if i < 0 {
		t.Fatalf("no binding that changes the footer with the row: %q", args)
	}
	bind := args[i]
	for _, want := range []string{
		"This row, Enter to: open alpha in Element", ", new password,", "This row, Enter to: set a password,",
		", take alpha down", "This row, Enter to: attach its session,", "Enter lists what can be done to the row",
	} {
		if !strings.Contains(bind+h.HeaderOf(0), want) {
			t.Fatalf("footer lacks %q: %q", want, bind)
		}
	}
	if !strings.Contains(h.HeaderOf(0), "This row, Enter to: ") || !strings.Contains(h.HeaderOf(0), "TEAM ") {
		t.Fatalf("the first row's footer and the column heading are shown at once: %q", h.HeaderOf(0))
	}
}

func TestASeatsMenuOffersMakingItTheCoordinatorByName(t *testing.T) {
	h := newRig(t)
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, "1"))
	if !slices.Contains(labels, "Make proj.1+local.podman the coordinator (alpha has none)") {
		t.Fatalf("seat menu %q", labels)
	}
	if slices.ContainsFunc(labels, func(l string) bool { return strings.Contains(l, "a worker") }) {
		t.Fatalf("a seat that is not the coordinator offers to stop being it: %q", labels)
	}
	footer := r.footerFor(h.row(t, r.snap, "1"))
	if !strings.Contains(footer, ", make it the coordinator,") {
		t.Fatalf("footer %q", footer)
	}
}

func TestTheCoordinatorsSeatMenuOffersToMakeItAWorkerAfterTheOrdinaryChoices(t *testing.T) {
	h := newRig(t)
	h.On(teamtest.SudoBus+"list alpha", strings.Replace(teamtest.BusList,
		"MEMBER\tproj.1+local.podman\tdev", "MEMBER\tproj.1+local.podman\tcoordinator", 1), 0)
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, "1"))
	worker := slices.Index(labels, "Make proj.1+local.podman a worker (alpha then has no coordinator)")
	help := slices.Index(labels, helpLabel)
	if worker < 0 || worker < help || slices.ContainsFunc(labels, func(l string) bool { return strings.Contains(l, "the coordinator (alpha has none)") }) {
		t.Fatalf("seat menu %q", labels)
	}
}

func TestASeatsMenuOnATeamWithACoordinatorOffersTheTakeoverAfterTheOrdinaryChoicesBeforeRemove(t *testing.T) {
	h := newRig(t)
	h.On(teamtest.SudoBus+"list alpha", strings.Replace(teamtest.BusList,
		"MEMBER\tproj.box+role.lxc\tops", "MEMBER\tproj.box+role.lxc\tcoordinator", 1), 0)
	r := h.run1(t)
	row := h.row(t, r.snap, "1")
	labels := h.labels(r, row)
	at := slices.IndexFunc(labels, func(l string) bool { return strings.HasPrefix(l, "Replace the coordinator, proj.box+role.lxc (") })
	if at < 0 || slices.ContainsFunc(labels, func(l string) bool { return strings.Contains(l, "the coordinator (alpha has none)") }) {
		t.Fatalf("seat menu %q", labels)
	}
	help := slices.Index(labels, helpLabel)
	if remove := slices.IndexFunc(labels, func(l string) bool { return strings.HasPrefix(l, "Remove seat proj.1+local.podman from alpha") }); remove != len(labels)-1 || at < help || at > remove {
		t.Fatalf("the takeover is after the ordinary choices and Remove seat is last: %q", labels)
	}
}

func TestChoosingMakeCoordinatorChangesTheRoleThroughSudo(t *testing.T) {
	h := newRig(t)
	h.On("sudo -n -v", "", 0)
	h.On(teamtest.SudoBus+"set-role alpha", "", 0)
	h.Script.Fzf = []string{"|YES"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actCoordinator, h.row(t, r.snap, "1")); err != nil {
		t.Fatal(err)
	}
	if !h.Fake.Called(teamtest.SudoBus + "set-role alpha proj.1+local.podman --role=coordinator") {
		t.Fatalf("calls %v", h.Fake.Calls())
	}
}

func TestEnterOnAnLxcMemberOffersItsRoleFirstAndParkingLast(t *testing.T) {
	h := newRig(t)
	h.inProject()
	h.startable(t, "joined", true)
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, "proj.box+role.lxc"))
	want := []string{
		"Start its session in its LXC container",
		"Make proj.box+role.lxc the coordinator (alpha has none)",
		"Open alpha in Element",
		"Start a ccy session in alpha, in this folder",
		"Add an LXC container's agent to alpha",
		"What the columns and the menu lines mean",
		"Park proj.box+role.lxc",
	}
	if !slices.Equal(labels, want) {
		t.Fatalf("menu %q,\nwant %q", labels, want)
	}
}

func TestChoosingTheRoleOfAnLxcMemberChangesItThroughTheSharedPath(t *testing.T) {
	h := newRig(t)
	h.On("sudo -n -v", "", 0)
	h.On(teamtest.SudoBus+"set-role alpha", "", 0)
	h.Script.Fzf = []string{"|YES"}
	r := h.run1(t)
	if _, err := r.do(context.Background(), actCoordinator, h.row(t, r.snap, "proj.box+role.lxc")); err != nil {
		t.Fatal(err)
	}
	if !h.Fake.Called(teamtest.SudoBus + "set-role alpha proj.box+role.lxc --role=coordinator") {
		t.Fatalf("calls %v", h.Fake.Calls())
	}
}
