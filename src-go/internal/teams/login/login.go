// Package login is how a person gets into a team's Matrix client, Element or Lightning, the one
// its host_vars name (Plan 00254 DESIGN-client-choice.md): setting the client up for the team
// (Element's profile, Lightning's instance), opening it, and issuing a person's password (shown
// once, never stored, offered for the clipboard). It owns those flows; the picker decides when
// to call them.
package login

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/lightning"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/playlock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/board"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/ops"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamsystemd"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// Login is the Matrix client and password flows. Every dependency is a field so a test stands in for
// each.
type Login struct {
	Kit     *flow.Kit
	Board   *board.Collector
	Ops     *ops.Ops
	Bus     *agentbus.Client
	Systemd *teamsystemd.Systemd
	Declare *declare.Client
	Runner  execx.Runner // wl-copy, wl-paste
	Getenv  func(string) string

	// copied is the password this run put on the clipboard, until SettleClipboard clears it.
	copied string
	// signingIn is the client the password shown last is for (Element, Lightning).
	signingIn string

	Home     string
	StateDir string
	HostVars string // the host_vars file a v2 declaration is read from
}

// New is the Login flows over a host.
func New(h *host.Host, kit *flow.Kit, b *board.Collector, o *ops.Ops) *Login {
	return &Login{
		Kit: kit, Board: b, Ops: o, Bus: h.Bus, Systemd: h.Systemd, Declare: h.Declare, Runner: h.Runner, Getenv: h.Getenv,
		Home: h.Home, StateDir: h.StateDir, HostVars: h.HostVars,
	}
}

// OpenTeam opens the team in its Matrix client, setting up the client's profile or instance
// first when it has none, and offering a password to each person not yet signed in there. The
// client starts apart from the picker, which goes on; a copied password is settled once it has
// started. A person with no session on the homeserver has never signed in; for a Lightning
// team, a person with sessions whose account the team's instance does not hold is signed in
// from another client only (an Element sign-in of a team since moved to Lightning), and is
// offered one too, the question defaulting to no because a new password signs those out.
func (l *Login) OpenTeam(ctx context.Context, snap *board.Snapshot, team string) (flow.Result, error) {
	defer l.SettleClipboard(ctx)
	c, err := l.clientOf(ctx, team)
	if err != nil {
		return flow.Refused, err
	}
	if res, setUpErr := l.ensureProfile(ctx, team, c); setUpErr != nil || res != flow.Done {
		return res, setUpErr
	}
	unused, err := l.lightningUnused(snap, team, c)
	if err != nil {
		return flow.Done, err
	}
	for _, row := range snap.Rows {
		if row.Team != team || row.Kind != board.KindHuman {
			continue
		}
		why := notSignedIn(snap, team, row.Member, unused)
		if why == "" {
			continue
		}
		l.Kit.Tell(why)
		set, err := l.SetPassword(ctx, snap, team, row.Member)
		if err != nil {
			return flow.Done, err
		}
		if set {
			// No "copy it": with Clipboard Indicator on, the password was not offered for the
			// clipboard and is typed from the screen.
			l.Kit.Tell("Press Enter to open " + c.Name + ", then sign in there as " + row.Member + " with the password shown above.")
			l.Kit.WaitForEnter(ctx)
		}
	}
	l.Kit.Tell("Opening " + team + " in " + c.Name + ".")
	return flow.Done, l.LaunchTeam(ctx, team, c)
}

// readyTeam is a team whose launcher is on this desktop, and the client it opens in.
type readyTeam struct {
	team   string
	client ops.Client
}

// OpenEveryTeam opens every team whose Matrix client is set up for it on this desktop, each in
// its own window: a team is its own homeserver, and a client window is signed in to one
// account. A team with no launcher for its client is named with how to set one up; nothing is
// asked, and no password is set (opening that one team does both).
func (l *Login) OpenEveryTeam(ctx context.Context, snap *board.Snapshot) (flow.Result, error) {
	clients, err := l.Declare.MatrixClients(ctx)
	if err != nil {
		l.Kit.ReportErr(err)
		l.Kit.Term.PrintError("which Matrix client each team opens in could not be read (above).")
		return flow.Refused, flow.Leave(term.ExitFailure)
	}
	var ready []readyTeam
	for _, team := range snap.Teams {
		c, err := ops.ClientNamed(clients.Of(team))
		if err != nil {
			l.Kit.Term.PrintError(err.Error())
			return flow.Refused, flow.Leave(term.ExitFailure)
		}
		_, statErr := os.Stat(l.Ops.Launcher(team, c))
		switch {
		case statErr == nil:
			ready = append(ready, readyTeam{team, c})
		case errors.Is(statErr, os.ErrNotExist):
			l.Kit.Tell(team + " has no " + c.Name + " " + c.Kept + " on this desktop yet: Open " + team + " in " + c.Name + " (on its row's menu) sets one up.")
		default:
			l.Kit.Term.PrintError("the " + c.Name + " launcher of " + team + " could not be looked for: " + statErr.Error())
			return flow.Refused, flow.Leave(term.ExitFailure)
		}
	}
	if len(ready) == 0 {
		return flow.Done, nil
	}
	l.Kit.Tell(openingWords(ready))
	for _, r := range ready {
		if err := l.LaunchTeam(ctx, r.team, r.client); err != nil {
			return flow.Done, err
		}
	}
	return flow.Done, nil
}

// openingWords is what OpenEveryTeam says it opens: the teams and their one client, or each
// team with its own.
func openingWords(ready []readyTeam) string {
	teams := make([]string, 0, len(ready))
	each := make([]string, 0, len(ready))
	one := true
	for _, r := range ready {
		teams = append(teams, r.team)
		each = append(each, r.team+" in "+r.client.Name)
		one = one && r.client == ready[0].client
	}
	if one {
		name := ready[0].client.Name
		return "Opening " + strings.Join(teams, ", ") + " in " + name + ": one window each (each team is its own Matrix server, and " +
			article(name) + " " + name + " window holds one account)."
	}
	return "Opening " + strings.Join(each[:len(each)-1], ", ") + " and " + each[len(each)-1] +
		": one window each (each team is its own Matrix server, and a window holds one account)."
}

// article is "an" before a name that starts with a vowel, else "a".
func article(name string) string {
	if strings.ContainsAny(name[:1], "AEIOU") {
		return "an"
	}
	return "a"
}

// LaunchTeam starts the team's client c apart from this terminal, in a scope of its own, and
// returns: the picker goes on. It ends the picker with a failure when the client did not start,
// which is the answer, not a side effect of an unchecked error. Who is signed in is read again
// afterwards, as the person is about to sign in.
func (l *Login) LaunchTeam(ctx context.Context, team string, c ops.Client) error {
	return l.launch(ctx, team, c, l.Ops.Launcher(team, c))
}

// launch is LaunchTeam for the launcher desktop names.
func (l *Login) launch(ctx context.Context, team string, c ops.Client, desktop string) error {
	log := filepath.Join(l.StateDir, c.Key+"-"+team+".log")
	err := l.Systemd.LaunchClient(ctx, teamsystemd.Launch{
		Team: team, Client: c.Name, Desktop: desktop, PID: os.Getpid(), Log: log,
	})
	if launchErr, ok := errors.AsType[*teamsystemd.LaunchError](err); ok {
		l.Kit.Term.PrintError(c.Name + " did not start; its messages are in " + l.Kit.Abbrev(launchErr.Log) + ":")
		if launchErr.Tail != "" {
			l.Kit.Tell(launchErr.Tail)
		}
		if launchErr.TailErr != nil {
			l.Kit.Tell(launchErr.TailErr.Error())
		}
		return flow.Leave(term.ExitFailure)
	}
	if err != nil {
		l.Kit.Term.PrintError(err.Error())
		return flow.Leave(term.ExitFailure)
	}
	l.Board.ForgetDevices(team)
	l.Kit.Tell(c.Name + " is starting; its own messages go to " + l.Kit.Abbrev(log) + ".")
	return nil
}

// PasswordRow sets a new password for the person on row, for the team's client. Someone with
// sessions on the homeserver is asked first, with the sessions it would sign out named; someone
// with none is signing in for the first time and is asked nothing. Either way the team's client
// is offered at once.
func (l *Login) PasswordRow(ctx context.Context, snap *board.Snapshot, row board.Row) (flow.Result, error) {
	if row.Kind != board.KindHuman {
		return l.Kit.Note(ctx, "A new "+snap.Client(row.Team).Name+" password is for one of the team's people (KIND human): choose one of their rows.")
	}
	set, err := l.passwordFor(ctx, snap, row)
	if err == nil && set {
		err = l.offerTeam(ctx, row.Team)
	}
	// The Enter that clears a password typed from the screen is the one that goes back to the
	// list; a copy's clear says more, on the list's own screen, which is held to be read.
	cleared := l.Kit.SecretShowing() && l.copied == ""
	l.SettleClipboard(ctx)
	if err != nil {
		return flow.Done, err
	}
	if !cleared {
		l.Kit.BackToList(ctx)
	}
	return flow.Done, nil
}

// SignOutPhrase is what a new password does to name's sessions, in words that follow "New
// password": "signs out guest's 2 sessions on the homeserver". They are the devices on the
// team's homeserver, whichever client made them (a new password signs out every one). It is
// empty when there are none.
func SignOutPhrase(snap *board.Snapshot, team, name string) string {
	count, known := snap.SessionsOf(team, name)
	switch {
	case !known:
		return "signs out " + name + "'s sessions on the homeserver"
	case count == 0:
		return ""
	case count == 1:
		return "signs out " + name + "'s 1 session on the homeserver"
	}
	return "signs out " + name + "'s " + strconv.Itoa(count) + " sessions on the homeserver"
}

// sessionsWarning is SignOutPhrase as the sentence the question carries.
func sessionsWarning(snap *board.Snapshot, team, name string) string {
	if phrase := SignOutPhrase(snap, team, name); phrase != "" {
		return "This " + phrase + "."
	}
	return name + " has no session on the homeserver to sign out."
}

// SetPassword asks, then sets name's password on team and shows it once. It says whether one
// was set. The answer defaults to Yes only for someone with no session on the homeserver (read,
// not unknown): they cannot sign in without a password, and a new one signs nothing out. Anyone
// else defaults to No, as a new password signs out their other devices.
func (l *Login) SetPassword(ctx context.Context, snap *board.Snapshot, team, name string) (bool, error) {
	count, known := snap.SessionsOf(team, name)
	yes, err := l.Kit.Confirm(ctx, passwordHeading(snap, team, name),
		"New "+snap.Client(team).Name+" password for "+name+"? Sets a new password for "+name+" on "+team+"'s homeserver and shows it here, once: it is stored nowhere. "+
			sessionsWarning(snap, team, name),
		"set a new password for "+name, known && count == 0)
	if err != nil {
		return false, err
	}
	if !yes {
		l.Kit.Tell("No password was set for " + name + ".")
		return false, nil
	}
	return l.IssuePassword(ctx, snap, team, name)
}

// passwordHeading is the heading of the questions about name's password in team, named for the
// team's client; the count is of name's sessions on the homeserver, from any client.
func passwordHeading(snap *board.Snapshot, team, name string) ui.Heading {
	context := name + " in team " + team
	if count, known := snap.SessionsOf(team, name); known {
		context += " · " + strconv.Itoa(count) + " sessions on the homeserver"
	}
	return flow.Here(team, name, snap.Client(team).Name+" password").About(context)
}

// IssuePassword sets name's password on team and shows it once, the question having been
// asked already. It says whether one was set.
func (l *Login) IssuePassword(ctx context.Context, snap *board.Snapshot, team, name string) (bool, error) {
	if !l.Kit.CanShowSecret() {
		l.Kit.Term.PrintError("stderr is not a terminal, so a new password would be written where a copy of it stays (a log, a file); " +
			"run ccy-teams in a terminal to set one.")
		l.Kit.Tell("No password was set for " + name + ".")
		return false, nil
	}
	if !l.Kit.SudoReady(ctx, "A password is set as root, by agent-bus (the team's admin token is root's).") {
		l.Kit.Tell("No password was set for " + name + ".")
		return false, nil
	}
	password, err := l.Bus.HumanPassword(ctx, team, name)
	if err != nil {
		l.Kit.ReportRootErr(err)
		l.Kit.Tell("No password was set for " + name + ", for the reason above.")
		return false, nil
	}
	// The person's sessions on the homeserver were signed out.
	l.Board.ForgetDevices(team)
	l.showLogin(snap, team, name, password)
	return true, l.offerCopy(ctx, passwordHeading(snap, team, name), name, password)
}

// NewPassword is the sign-in offered straight after a team is made, for a person of it: the
// teams are read again for the homeserver the sign-in is shown for. A copied password is left
// on the clipboard for the wizard's SettleClipboard, once the team's client has been offered. A
// leave with success is success, the cancelled exit is a cancellation, and any other leave is a
// failure this flow has already explained.
func (l *Login) NewPassword(ctx context.Context, team, human string) error {
	snap, err := l.Board.Refresh(ctx)
	if err != nil {
		return err
	}
	_, err = l.IssuePassword(ctx, snap, team, human)
	return offerResult(err)
}

// SignInGap is, after teams were applied (whether or not the apply passed: the play creates
// each person's account with a password nobody is shown), the sign-in of everyone declared in
// them who has no session: offered when ask, else said with the exact way to do it. What
// cannot be read (the homeserver may not be up after a failed apply) is said too, with the same
// way, never skipped.
//
// Signed in means a session (device) on the team's homeserver (agent-bus human devices),
// whichever client made it, so it does not say the team's own client is signed in. No client's
// data root can say that: Element and Lightning both keep the session token in the keyring, and
// the play writes a Lightning instance's folders before it is ever opened. Only the way to sign
// in names the team's client.
func (l *Login) SignInGap(ctx context.Context, teams []string, ask bool) error {
	if len(teams) == 0 {
		return nil
	}
	defer l.SettleClipboard(ctx)
	snap, err := l.Board.Collect(ctx)
	if err != nil {
		l.Kit.ReportErr(err)
		l.Kit.Tell("Whether the people of " + strings.Join(teams, " ") + " can sign in could not be read (above).")
		l.Kit.Tell(howToSignIn(teams[0], l.ClientName(ctx, teams[0])))
		return nil
	}
	for _, team := range teams {
		if err = l.signInGapOf(ctx, snap, team, ask); err != nil {
			return offerResult(err)
		}
	}
	return nil
}

// howToSignIn is the way a person who has no session gets a password, for the first one of
// team's people (the picker offers each person who has never signed in), in the client named.
func howToSignIn(team, client string) string {
	return "To sign in: ccy-teams, Enter on " + team + ", choose Open " + team +
		" in " + client + ": it offers each person who has never signed in a password."
}

// Open is the team's client opened straight after a team is made, with the same answers as
// NewPassword.
func (l *Login) Open(ctx context.Context, team string) error {
	c, err := l.clientOf(ctx, team)
	if err != nil {
		return offerResult(err)
	}
	return offerResult(l.LaunchTeam(ctx, team, c))
}

// SettleClipboard ends a shown password: the screen it is shown on, and its copy. With no copy
// it waits for the Enter that says the person has signed in, and leaves the password's screen.
// With a copy it waits for Enter (at most pasteWait), leaves the screen, then clears the
// clipboard if it still holds the password, and leaves it alone if something else was copied
// since. A read or a clear that fails is said, with the password possibly still on the
// clipboard. The read and the clear run even when ctx is done (Ctrl-C), so an interrupted run
// does not leave the password behind, on the clipboard or on the screen. The primary selection
// is never set, so it is not touched. It does nothing when no password was shown.
func (l *Login) SettleClipboard(ctx context.Context) {
	password := l.copied
	if password == "" {
		l.Kit.EndSecret(ctx, "Once you have signed in to "+l.client()+", press Enter here to clear the password from the screen.")
		return
	}
	l.copied = ""
	l.Kit.Tell("Paste the password into " + l.client() + ", then press Enter here (within " + pasteWaitWords + ") to clear it from the clipboard and the screen.")
	waitCtx, cancel := context.WithTimeout(ctx, pasteWait)
	l.Kit.WaitForEnter(waitCtx)
	timedOut := errors.Is(waitCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	cancel()
	l.Kit.HideSecret()
	if timedOut {
		l.Kit.Tell("No Enter within " + pasteWaitWords + ".")
	}
	const stillThere = "the password may still be on the clipboard; copy something else to replace it."
	held, err := l.clipboardHolds(context.WithoutCancel(ctx), password)
	if err != nil {
		l.Kit.Term.PrintError("the clipboard could not be read back (" + err.Error() + "), so it was not cleared: " + stillThere)
		return
	}
	if !held {
		l.Kit.Tell("The clipboard no longer holds the password (something else was copied), so it was left as it is.")
		return
	}
	if err = l.clearClipboard(context.WithoutCancel(ctx)); err != nil {
		l.Kit.Term.PrintError("wl-copy --clear failed (" + err.Error() + "): " + stillThere)
		return
	}
	l.Kit.Tell("The password was cleared from the clipboard. GNOME or a clipboard history may still keep a copy of it: " +
		"copy something else if in doubt.")
}

// ClientName is the name of the client team opens in, for a sentence that tells the person what
// to do; "its Matrix client" when that cannot be read, which is then said.
func (l *Login) ClientName(ctx context.Context, team string) string {
	c, err := l.Ops.ClientOf(ctx, team)
	if err != nil {
		l.Kit.ReportErr(err)
		return "its Matrix client"
	}
	return c.Name
}

// lightningUnused is whether team opens in Lightning and its instance on this desktop holds
// no account of any of its humans: nobody has signed in to it yet. ccy-teams does not know which
// human this desktop is, so it asks of every one; once any has signed in, none is asked about.
func (l *Login) lightningUnused(snap *board.Snapshot, team string, c ops.Client) (bool, error) {
	if c != ops.Lightning {
		return false, nil
	}
	for _, row := range snap.Rows {
		if row.Team != team || row.Kind != board.KindHuman {
			continue
		}
		holds, err := lightning.HoldsAccount(l.Home, team, "@"+row.Member+":"+snap.Server[team])
		if err != nil || holds {
			return false, err
		}
	}
	return true, nil
}

// notSignedIn is why person is to be offered a password as team opens, or "" when there is
// none: they have no session on the homeserver, or they have some, from another client, while
// the team's Lightning instance here is unused.
func notSignedIn(snap *board.Snapshot, team, person string, lightningUnused bool) string {
	if snap.SignedIn[team+"|"+person] == board.WordNeverSignedIn {
		return person + " has never signed in to " + team + "."
	}
	count, known := snap.SessionsOf(team, person)
	if !lightningUnused || !known || count == 0 {
		return ""
	}
	return person + " has " + sessionCount(count) + " on " + team + "'s homeserver, from another client, and nobody is signed in to " +
		team + "'s Lightning on this desktop yet."
}

// sessionCount is "1 session" or "3 sessions".
func sessionCount(n int) string {
	if n == 1 {
		return "1 session"
	}
	return strconv.Itoa(n) + " sessions"
}

// clientOf is the Matrix client team opens in (Plan 00254 DESIGN-client-choice.md: its own
// client, else agent_bus_matrix_client, else Element), read from the host_vars now. When it
// cannot be read the reason is said and the flow ends with a failure.
func (l *Login) clientOf(ctx context.Context, team string) (ops.Client, error) {
	c, err := l.Ops.ClientOf(ctx, team)
	if err != nil {
		l.Kit.ReportErr(err)
		l.Kit.Term.PrintError("which Matrix client " + team + " opens in could not be read (above).")
		return ops.Client{}, flow.Leave(term.ExitFailure)
	}
	return c, nil
}

func (l *Login) signInGapOf(ctx context.Context, snap *board.Snapshot, team string, ask bool) error {
	if why := snap.MembersUnknown[team]; why != "" {
		l.Kit.Tell("Who is signed in to " + team + " could not be read (" + why + ").")
		l.Kit.Tell(howToSignIn(team, snap.Client(team).Name))
		return nil
	}
	for _, row := range snap.Rows {
		if row.Team != team || row.Kind != board.KindHuman {
			continue
		}
		var err error
		switch word := snap.SignedIn[team+"|"+row.Member]; {
		case word == board.WordNeverSignedIn:
			err = l.offerSignIn(ctx, snap, team, row.Member, ask)
		case strings.HasSuffix(word, " signed in"):
		default:
			l.Kit.Tell("Whether " + row.Member + " has signed in to " + team + " could not be read (" + word + ").")
			l.Kit.Tell(howToSignIn(team, snap.Client(team).Name))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Login) offerSignIn(ctx context.Context, snap *board.Snapshot, team, name string, ask bool) error {
	l.Kit.Tell(name + " has never signed in to " + team + ".")
	if ask {
		set, err := l.askSignIn(ctx, snap, team, name)
		if err != nil || set {
			return err
		}
	}
	l.Kit.Tell(howToSignIn(team, snap.Client(team).Name))
	return nil
}

// askSignIn asks, then sets the password. Leaving the question (Ctrl-C) is a no, said without
// "nothing was changed": the apply ran. It says whether a password was set. No is the default
// (decision A12).
func (l *Login) askSignIn(ctx context.Context, snap *board.Snapshot, team, name string) (bool, error) {
	yes, err := l.Kit.Gum.Confirm(ctx, flow.Here(team, name, "Sign in").About(name+" in team "+team+" · just added"), "Sign "+name+" in to "+snap.Client(team).Name+" now? A password is set and shown here once.", false)
	if errors.Is(err, ui.ErrCancelled) || (err == nil && !yes) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	set, err := l.IssuePassword(ctx, snap, team, name)
	if errors.Is(offerResult(err), ui.ErrCancelled) {
		return set, nil // left the copy offer; the password was shown
	}
	return set, err
}

// ensureProfile is Done when the team has its launcher for c (the play writes it with the
// profile or instance), setting c up for it when it has none. Another client's launcher does
// not count: the team opens in c.
func (l *Login) ensureProfile(ctx context.Context, team string, c ops.Client) (flow.Result, error) {
	_, statErr := os.Stat(l.Ops.Launcher(team, c))
	switch {
	case errors.Is(statErr, os.ErrNotExist):
		return l.setUpClient(ctx, team, c)
	case statErr != nil:
		l.Kit.Term.PrintError("the " + c.Name + " launcher could not be looked for: " + statErr.Error())
		return flow.Refused, flow.Leave(term.ExitFailure)
	}
	return flow.Done, nil
}

// passwordFor sets row's password, asking first unless the person has no session on the
// homeserver.
func (l *Login) passwordFor(ctx context.Context, snap *board.Snapshot, row board.Row) (bool, error) {
	if count, known := snap.SessionsOf(row.Team, row.Member); known && count == 0 {
		return l.IssuePassword(ctx, snap, row.Team, row.Member)
	}
	return l.SetPassword(ctx, snap, row.Team, row.Member)
}

// offerTeam asks whether to open the team in its client now, setting the client up first when
// it is not. The cursor starts on Exit (decision A12).
func (l *Login) offerTeam(ctx context.Context, team string) error {
	c, err := l.clientOf(ctx, team)
	if err != nil {
		return err
	}
	yes, err := l.Kit.Confirm(ctx, flow.Here(team, "Open in "+c.Name).About("team "+team),
		"Open "+team+" in "+c.Name+" now? "+c.Name+" opens in a window of its own; ccy-teams stays here.", "open "+team+" in "+c.Name, false)
	if err != nil || !yes {
		return err
	}
	res, err := l.ensureProfile(ctx, team, c)
	if err != nil || res != flow.Done {
		return err
	}
	l.Kit.Tell("Opening " + team + " in " + c.Name + ".")
	return l.LaunchTeam(ctx, team, c)
}

// setUpClient offers a missing profile or instance of c: declare the team's entry in the list
// of teams this desktop's human watches, and run the play that writes it. Done means the
// launcher now exists; anything else is why the caller should stop.
func (l *Login) setUpClient(ctx context.Context, team string, c ops.Client) (flow.Result, error) {
	if err := l.Kit.NeedGum(); err != nil {
		return flow.Refused, err
	}
	missing := c.Name + " " + c.Kept
	l.Kit.Term.Say(team + " has no " + missing + " on this desktop yet.")
	yes, err := l.Kit.AskYes(ctx, flow.Here(team, missing).About("team "+team+" · no "+missing+" on this desktop"),
		"Set one up now? It installs "+ops.InstallWords(c)+" if needed (sudo asks for your password).", true)
	if err != nil {
		return flow.Refused, err
	}
	if !yes {
		return l.Kit.Refuse(ctx, "Nothing set up. Opening the team in "+c.Name+" offers it again.")
	}
	// The entry is declared and its play run in one hold of the play lock: a wait for it that
	// does not end in the lock declares nothing.
	err = l.Ops.Locked(ctx, "set up "+c.Name+" for "+team, func(ctx context.Context) error {
		if _, declErr := l.Declare.Element(ctx, team); declErr != nil {
			l.Kit.ReportErr(declErr)
			return declErr
		}
		return l.Ops.RunElementPlay(ctx, []string{team})
	})
	if errors.Is(err, playlock.ErrNotTaken) {
		return l.Kit.Refuse(ctx, "Nothing set up: the play lock was not free (above). Opening the team in "+c.Name+" offers it again.")
	}
	if err != nil {
		return l.Kit.Refuse(ctx, team+" was not set up in "+c.Name+", for the reason above.")
	}
	return flow.Done, nil
}

// showLogin shows what to sign in to the team's client with on the secret screen (the terminal's
// alternate screen), which SettleClipboard leaves: the password is kept nowhere, not even in
// the terminal's scrollback.
func (l *Login) showLogin(snap *board.Snapshot, team, name, password string) {
	url, known := snap.URL[team], true
	if url == "" {
		url, known = "unknown: "+missingAddress(snap, team), false
	}
	server := snap.Server[team]
	if server == "" {
		server = team + ".agent-bus.internal"
	}
	c := snap.Client(team)
	l.signingIn = c.Name
	heading, shown := c.Name+" sign-in for "+name+", team "+team, password
	if l.Kit.Term.ColourOn(l.Kit.Stderr) {
		heading, shown = term.Bold+heading+term.Reset, term.Bold+password+term.Reset
	}
	l.Kit.ShowSecret("\n" + heading + "\n" +
		fmt.Sprintf("  %-11s %s\n", "Homeserver", url) +
		fmt.Sprintf("  %-11s %s\n", "Username", name) +
		fmt.Sprintf("  %-11s %s\n", "Matrix ID", "@"+name+":"+server) +
		fmt.Sprintf("  %-11s %s\n", "Password", shown))
	const kept = "Shown on a screen of its own, which is cleared when you are done with it: it is kept nowhere. "
	if known {
		l.Kit.Tell(kept + "The team's " + c.Name + " " + c.Kept + " has the homeserver set already.")
	} else {
		l.Kit.Tell(kept + "Without the homeserver's address the team's " + c.Name + " " + c.Kept + " cannot have it: " +
			"set it in the host_vars, then run ccy-teams apply " + team + ".")
	}
	// The homeserver keeps no record of a lockout a tool could read (Plan 00203 gap 10).
	refused := "the homeserver refuses more sign-ins to this account for a while"
	if c == ops.Element {
		refused = "Element says \"Too many login attempts for this account\""
	}
	l.Kit.Tell("A few sign-ins in a row, or a few wrong passwords, and " + refused + ": wait, it clears by itself within minutes " +
		"and retrying does not lengthen it (agent-bus health status gives the exact limits).")
}

// client is the name of the client a password shown is to be typed into: the last one
// showLogin showed a sign-in for.
func (l *Login) client() string {
	if l.signingIn == "" {
		return ops.Element.Name
	}
	return l.signingIn
}

// missingAddress is what the declaration lacks for team's homeserver address: the team itself,
// its port, or a host (its listen address, else agent_bus_address).
func missingAddress(snap *board.Snapshot, team string) string {
	switch port, declared := snap.Port[team]; {
	case !declared:
		return team + " is not declared present in the host_vars"
	case port == "-":
		return team + " declares no port in the host_vars"
	}
	return team + " has no listen address and agent_bus_address is not set in the host_vars"
}

// offerCopy, in a Wayland session, offers to put the password on the clipboard. It goes to
// wl-copy on stdin, never in its arguments, which any process can read. GNOME reads a new
// selection at once and keeps serving its own copy, so nothing erases itself: the password
// stays on the clipboard until SettleClipboard, which the flow calls once the team's client is
// open to paste into, clears it if the clipboard still holds it. Outside Wayland nothing is offered;
// the password is on screen. Nor is it without wl-paste (the clipboard could not be read back
// to clear it), or while the Clipboard Indicator extension is on (or that cannot be read): it
// keeps every new selection in its history, past any clear; it honours no password-manager hint.
func (l *Login) offerCopy(ctx context.Context, h ui.Heading, name, password string) error {
	if l.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}
	if problem := l.clipboardToolProblem(); problem != "" {
		l.Kit.Term.PrintError(problem)
		return nil
	}
	kept, keptErr := l.clipboardHistory(ctx)
	switch kept {
	case historyOff:
	case historyUnknown:
		l.Kit.Term.PrintError("whether the Clipboard Indicator extension is on could not be read (" + keptErr.Error() +
			"), so the password is not offered for the clipboard; type it from above.")
		return nil
	case historyOn:
		l.Kit.Tell("The password is not offered for the clipboard: the Clipboard Indicator extension is on, " +
			"and it keeps everything copied in its history, past any clear. Type it from above.")
		return nil
	}
	yes, err := l.Kit.Confirm(ctx, h.Push("Copy"),
		"Copy the password? Put "+name+"'s new password on the clipboard, to paste into "+l.client()+". "+
			"Once you have pasted it, press Enter here: ccy-teams then clears the clipboard if it still holds the password "+
			"(after "+pasteWaitWords+" it does so without the Enter).",
		"copy the password", true)
	if err != nil || !yes {
		return err
	}
	if failed := l.copyToClipboard(ctx, password); failed != "" {
		l.Kit.Term.PrintError("wl-copy failed (" + failed + "), so the password is not on the clipboard; copy it from above.")
		return nil
	}
	l.copied = password
	l.Kit.Tell("The password is on the clipboard.")
	return nil
}

// clipboardToolProblem is why the password cannot be offered for the clipboard for want of a
// tool (wl-copy to put it there, wl-paste to read it back and clear it), or "" when both are
// there. A tool that could not be looked for is said so, never as not installed.
func (l *Login) clipboardToolProblem() string {
	const install = "playbooks/imports/play-claude-yolo.yml installs wl-clipboard."
	have, err := l.Kit.HasTool("wl-copy")
	if err != nil {
		return err.Error() + ", so the password is not offered for the clipboard; copy it from above."
	}
	if !have {
		return "wl-copy is not installed, so the password cannot be put on the clipboard; copy it from above. " + install
	}
	have, err = l.Kit.HasTool("wl-paste")
	if err != nil {
		return err.Error() + ", so the password is not offered for the clipboard; copy it from above."
	}
	if !have {
		return "wl-paste is not installed, so a copied password could not be cleared from the clipboard; copy it from above. " + install
	}
	return ""
}

// pasteWait is how long SettleClipboard waits for the Enter that says the password was pasted;
// clipboardBound bounds each read and clear of the clipboard.
const (
	pasteWait      = 45 * time.Second
	pasteWaitWords = "45 seconds"
	clipboardBound = 10 * time.Second
)

// clipboardHolds is whether the clipboard holds exactly password. The content is read from
// wl-paste's output, never shown or logged, and compared in constant time.
func (l *Login) clipboardHolds(ctx context.Context, password string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, clipboardBound)
	defer cancel()
	res, err := l.Runner.Run(ctx, execx.Cmd{Name: "wl-paste", Args: []string{"--no-newline"}})
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(res.Stdout, []byte(password)) == 1, nil
}

// clearClipboard empties the clipboard (not the primary selection).
func (l *Login) clearClipboard(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, clipboardBound)
	defer cancel()
	_, err := l.Runner.Run(ctx, execx.Cmd{Name: "wl-copy", Args: []string{"--clear"}, Stderr: l.Kit.Stderr})
	return err
}

// clipboardHistoryUUID is the Clipboard Indicator extension vars/gnome-shell-extensions.yml
// installs and enables.
const clipboardHistoryUUID = "clipboard-indicator@tudmotu.com"

// history is whether a clipboard history keeps what is copied.
type history int

const (
	historyOff     history = iota
	historyOn              // Clipboard Indicator is enabled
	historyUnknown         // the enabled extensions could not be read (gsettings said why)
)

// clipboardHistory is whether GNOME Shell's enabled extensions include Clipboard Indicator,
// and, when that could not be read, why. With no gsettings there is no GNOME Shell, so it is off;
// a failed look for gsettings is unknown.
func (l *Login) clipboardHistory(ctx context.Context) (history, error) {
	haveSettings, lookErr := l.Kit.HasTool("gsettings")
	if lookErr != nil {
		return historyUnknown, lookErr
	}
	if !haveSettings {
		return historyOff, nil
	}
	res, err := l.Runner.Run(ctx, execx.Cmd{
		Name: "gsettings", Args: []string{"get", "org.gnome.shell", "enabled-extensions"}, Stderr: l.Kit.Stderr,
	})
	switch {
	case err != nil:
		return historyUnknown, err
	case strings.Contains(string(res.Stdout), "'"+clipboardHistoryUUID+"'"):
		return historyOn, nil
	}
	return historyOff, nil
}

// copyToClipboard puts text on the clipboard; it is how wl-copy failed, or "" when it took it.
func (l *Login) copyToClipboard(ctx context.Context, text string) string {
	_, err := l.Runner.Run(ctx, execx.Cmd{Name: "wl-copy", Stdin: strings.NewReader(text), Stderr: l.Kit.Stderr})
	if err != nil {
		return err.Error()
	}
	return ""
}

func offerResult(err error) error {
	code, left := flow.ExitCodeOf(err)
	switch {
	case err == nil, left && code == term.ExitOK:
		return nil
	case left && code == term.ExitCancelled:
		return ui.ErrCancelled
	case left:
		return fmt.Errorf("it stopped with exit %d", code)
	}
	return err
}
