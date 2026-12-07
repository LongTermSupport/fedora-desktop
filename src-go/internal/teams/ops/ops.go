// Package ops is what ccy-teams does to the machine: apply a team (the play), take one down
// (remove), back one up and restore it (the installer), and install Element and write the
// teams' profiles (the Element play). Each is the flow a command line runs, asking its
// questions on the terminal and answering the exit code that command would.
package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/agentbus"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/playlock"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/sudo"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/config"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/host"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/lxcrecord"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// FlagAll is apply's "every team out of date or not built".
const FlagAll = "--all"

// errOpFailed is a flow that failed after saying why: the caller prints nothing more.
var errOpFailed = errors.New("failed, and said why")

// Ops is the flows that change what runs on this machine: apply and remove (the play),
// backup and restore (the installer). Every dependency is a field, so a test supplies a
// scripted runner and buffers and nothing here touches the real system.
type Ops struct {
	Cfg     config.Config
	Runner  execx.Runner
	Declare *declare.Client
	Sudo    *sudo.Sudo
	Bus     *agentbus.Client // its Root is Sudo: the installer calls
	Gum     *ui.Gum
	Picker  *ui.Picker
	Term    *term.Term
	Stdin   io.Reader
	Stdout  io.Writer

	// IsTerminal is the one terminal rule of these flows: a question is asked only when
	// Stdin and Term.Err are both terminals (stdout may be piped; the questions are drawn
	// on the terminal through stdin and stderr).
	IsTerminal func(v any) bool

	// Refresh is collect_teams + read_status: the applied state of every team declared or
	// built. It reports its own failures and returns an error to stop on.
	Refresh func(ctx context.Context) (map[string]declare.Status, error)

	NeedCheckout func() error                      // reports its own refusal
	LookPath     func(name string) (string, error) // the PATH lookup of a tool
	FileExists   func(path string) (bool, error)
	Width        func(ctx context.Context) int // the terminal's columns; nil or small means 80

	// Changed is told when a flow that may have changed a team ran (even one that failed
	// part way), so what was read of the machine and kept is read again.
	Changed func()

	// SignInGap, when set, is told which teams were applied (the apply passed or not) and
	// whether a question may be asked: it offers, or says how to do, the sign-in of each
	// person of them who has no Element session.
	SignInGap func(ctx context.Context, teams []string, ask bool) error

	// SessionsIn, when set, is every running session in the team (SPEC-hot-control.md H29), and
	// TakeOut takes one off it while it runs (ccy-teams session remove), saying each step;
	// whether it did.
	SessionsIn func(ctx context.Context, team string) ([]string, error)
	TakeOut    func(ctx context.Context, session, team string) bool
	// ForgetTeam, when set, removes the records of the team's seats' conversations in every
	// checkout that holds seats (conversation.ForgetTeam) once the team is down (issue 417).
	ForgetTeam func(team string) error
	// StoppedIn, when set, is every stopped session whose record still names the team on the
	// agent bus, asked while the team is up (its running sessions were taken off it by then);
	// TakeStoppedOff takes the team out of those sessions' records and keeper reports once the
	// team is down, before ForgetTeam (R36 review finding 3). Both or neither are set.
	StoppedIn      func(team string) ([]string, error)
	TakeStoppedOff func(team string, names []string) error

	// PlayLock takes the host's play lock, the one every play run shares; PlayLockWait bounds
	// how long a flow waits for another run to let it go (Locked).
	PlayLock     *playlock.Waiter
	PlayLockWait time.Duration
	// held is the play lock while a flow holds it: the plays it runs are handed it.
	held *playlock.Lock
}

// ElementLauncher is the desktop file the Element play writes for a team.
func (o *Ops) ElementLauncher(team string) string {
	return filepath.Join(o.Cfg.Home, ".local/share/applications", "agent-bus-"+team+"-element.desktop")
}

// New is the Ops of a host. refresh reads the applied state of every team (the board's
// Statuses); changed, when not nil, is told whenever a flow may have changed a team.
func New(h *host.Host, refresh func(context.Context) (map[string]declare.Status, error), changed func()) *Ops {
	return &Ops{
		Cfg: h.Config, Runner: h.Runner, Declare: h.Declare, Sudo: h.Sudo, Bus: h.Bus, Gum: h.Gum, Picker: h.Picker,
		Term: h.FreshTerm(), Stdin: h.Stdin, Stdout: h.Stdout, IsTerminal: h.Term.IsTerminal,
		Refresh: refresh, NeedCheckout: h.NeedCheckout, LookPath: h.LookPath, FileExists: exists, Changed: changed,
		PlayLock: playlock.New(h.Getenv), PlayLockWait: DefaultPlayLockWait,
	}
}

// exists is whether path is there; a path that cannot be looked at (a loop above it, no
// permission, an I/O error) is an error, never taken for one that is not there.
func exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if fsx.Absent(err) {
		return false, nil
	}
	return false, fmt.Errorf("looking at %s: %w", path, err)
}

// RunElementPlay is play-agent-bus-element.yml, then each named team's launcher must be there,
// in the play lock (the caller's hold, or its own).
func (o *Ops) RunElementPlay(ctx context.Context, teams []string) error {
	return o.Locked(ctx, "set up Element for "+strings.Join(teams, " "), func(ctx context.Context) error {
		return o.runElementPlay(ctx, teams)
	})
}

// ApplyTeams runs the play for those teams, then reads each one's stamp back: done only
// when every one is up to date (its homeserver started, its room and people made). A team
// with an Element profile declared has it written by its own play, here too. All of it is in
// the play lock: the caller's hold (a flow that wrote the host_vars in it), or its own. A
// failure has already been said; a lock not taken wraps playlock.ErrNotTaken.
func (o *Ops) ApplyTeams(ctx context.Context, teams []string) error {
	defer o.changed()
	return o.Locked(ctx, "apply "+strings.Join(teams, " "), func(ctx context.Context) error {
		return o.applyHeld(ctx, teams)
	})
}

// Apply is "ccy-teams apply <team> | --all": bring a team, or every team out of date or not
// built, to what the host_vars declare. Never a team declared absent or no longer declared:
// taking a team down is remove's, one team at a time.
func (o *Ops) Apply(ctx context.Context, args []string) term.ExitCode {
	defer o.changed()
	if err := o.NeedCheckout(); err != nil {
		return term.ExitFailure
	}
	if len(args) != 1 {
		return o.usageError("'apply' takes one team, or --all.")
	}
	status, err := o.Refresh(ctx)
	if err != nil {
		return term.ExitFailure
	}
	var targets []string
	if args[0] == FlagAll {
		all, code, done := o.allTargets(status)
		if done {
			return code
		}
		targets = all
	} else {
		team := args[0]
		s := status[team]
		switch s.State {
		case declare.ApplyOutdated, declare.ApplyUnbuilt, declare.ApplyCurrent:
			targets = []string{team}
		case declare.ApplyDecide, declare.ApplyRemoved:
			return o.usageError("team " + team + " is not declared present; ccy-teams remove " + team + " takes a team down.")
		case declare.ApplyUnreadable:
			return o.usageError("team " + team + "'s entry cannot be read: " + s.Detail + ".")
		case declare.ApplyAbsent:
			fallthrough
		default:
			return o.usageError("team " + team + " is not declared in " + o.home(o.Cfg.HostVars) + ".")
		}
	}
	if err := o.ApplyTeams(ctx, targets); errors.Is(err, playlock.ErrNotTaken) {
		o.Term.PrintError("nothing was applied: " + strings.Join(targets, " ") + ". Once the other play run has finished, ccy-teams apply " +
			strings.Join(targets, " ") + " applies it.")
		return LockExit(err)
	} else if err != nil {
		o.Term.PrintError("not applied: " + strings.Join(targets, " ") +
			". Their entries stay as declared; once the cause above is fixed, ccy-teams apply runs the play again.")
		return o.signInAfter(ctx, targets, term.ExitFailure)
	}
	return o.signInAfter(ctx, targets, term.ExitOK)
}

// signInAfter looks at who of the applied teams cannot sign in to Element yet: the play made
// their accounts whether or not the apply then passed. The apply's own result stands; a flow
// that itself failed is said and fails a passed apply.
func (o *Ops) signInAfter(ctx context.Context, teams []string, result term.ExitCode) term.ExitCode {
	if o.SignInGap == nil {
		return result
	}
	o.changed() // who is signed in was read before the play; read it again
	if err := o.SignInGap(ctx, teams, o.interactive()); err != nil {
		o.Term.PrintError(err.Error())
		return term.ExitFailure
	}
	return result
}

func (o *Ops) changed() {
	if o.Changed != nil {
		o.Changed()
	}
}

// interactive reports whether there is a terminal to ask on.
func (o *Ops) interactive() bool {
	return o.IsTerminal(o.Stdin) && o.IsTerminal(o.Term.Err)
}

// playJSON is the play's extra vars exactly as Python's json.dumps writes them.
func playJSON(teams []string) string {
	quoted := make([]string, 0, len(teams))
	for _, t := range teams {
		quoted = append(quoted, strconv.QuoteToASCII(t))
	}
	return `{"agent_bus_only_teams": [` + strings.Join(quoted, ", ") + `]}`
}

// usageError is the "ccy-teams: ... See ccy-teams --help." refusal.
func (o *Ops) usageError(msg string) term.ExitCode {
	o.Term.Printf("ccy-teams: %s See ccy-teams --help.\n", msg)
	return term.ExitUsage
}

// cancelled is the person leaving a question.
func (o *Ops) cancelled() term.ExitCode {
	o.Term.Printf("Cancelled; nothing was changed.\n")
	return term.ExitCancelled
}

// playStatus is the exit status a failed play gave, 1 if it never ran: said in a message and
// compared with run.bash's 75, never the tool's own exit.
func playStatus(err error) int {
	if ee, ok := errors.AsType[*execx.ExitError](err); ok {
		return ee.Code
	}
	return int(term.ExitFailure)
}

// home abbreviates the home directory as ~ in a path shown to the person.
func (o *Ops) home(path string) string {
	return term.AbbrevHome(path, o.Cfg.Home)
}

// childExit is the exit status of a failed child: a code the tools document (64, 75, 77, 78,
// 130) reaches the caller, any other is 1 (term.FromChild). A child that could not run at
// all, or an error of ours, is said and is 1. A declare.py failure is said here too, since the
// client captured what declare printed.
func (o *Ops) childExit(err error) term.ExitCode {
	if de, ok := errors.AsType[*declare.Error](err); ok {
		if de.Stderr != "" {
			o.Term.Printf("%s\n", de.Stderr)
		}
		return term.FromChild(de.Code)
	}
	if ce, ok := errors.AsType[*agentbus.CommandError](err); ok {
		return term.FromChild(ce.Code)
	}
	if ee, ok := errors.AsType[*execx.ExitError](err); ok {
		return term.FromChild(ee.Code)
	}
	o.Term.PrintError(err.Error())
	return term.ExitFailure
}

// runPlay is play-agent-bus.yml for those teams alone, given the host_vars ccy-teams wrote
// (Config.PlayVars) before the scope, so the scope wins; run by its own shebang (run.bash's
// single-play mode knows how this machine gives Ansible its sudo password), streamed. Changed is
// told as soon as it has run, passed or not, so the read of the teams that checks what it did
// is a new one.
func (o *Ops) runPlay(ctx context.Context, teams []string) error {
	o.Term.Say("Running play-agent-bus.yml for " + strings.Join(teams, " ") +
		": it starts each team's homeserver, and creates its room and its people's accounts.")
	if err := o.checkPlay(o.Cfg.Play); err != nil {
		return err
	}
	files, env := o.held.Delegate()
	if files == nil {
		return fmt.Errorf("%w: play-agent-bus.yml", errPlayOutsideLock)
	}
	hostVars, err := o.Cfg.PlayVars()
	if err != nil {
		return fmt.Errorf("play-agent-bus.yml: %w", err)
	}
	_, err = o.Runner.Run(ctx, execx.Cmd{
		Name: o.Cfg.Play, Args: append(hostVars, "-e", playJSON(teams)), Env: env, ExtraFiles: files,
		Stdin: o.Stdin, Stdout: o.Stdout, Stderr: o.Term.Err,
	})
	o.changed()
	if err != nil {
		return fmt.Errorf("play-agent-bus.yml: %w", err)
	}
	return nil
}

// errPlayOutsideCheckout is a play path that is not the checkout's own.
var errPlayOutsideCheckout = errors.New("refusing to run a play from outside the checkout")

// checkPlay accepts a play only if it is an absolute path inside the checkout, once cleaned
// (so ".." cannot climb out), unless the environment is trusted for tests.
func (o *Ops) checkPlay(play string) error {
	if trustPlays {
		return nil
	}
	rel, err := filepath.Rel(o.Cfg.RootDir, filepath.Clean(play))
	if !filepath.IsAbs(play) || err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return fmt.Errorf("%w: %q is not under %s",
			errPlayOutsideCheckout, play, o.Cfg.RootDir)
	}
	return nil
}

// elementTeams is those of the named teams that have an Element profile declared, in the
// order declare lists them.
func (o *Ops) elementTeams(ctx context.Context, teams []string) ([]string, error) {
	profiles, err := o.Declare.ElementTeams(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range profiles {
		if slices.Contains(teams, p.Team) {
			out = append(out, p.Team)
		}
	}
	return out, nil
}

// allTargets sorts the teams for "apply --all": out of date or unbuilt ones are to be
// applied, those awaiting a decision are named and left, and unreadable ones refuse the
// whole run. done is true when the run ends here, with code.
func (o *Ops) allTargets(status map[string]declare.Status) ([]string, term.ExitCode, bool) {
	var targets []string
	var waiting, broken []string
	for _, team := range slices.Sorted(maps.Keys(status)) {
		s := status[team]
		switch s.State {
		case declare.ApplyOutdated, declare.ApplyUnbuilt:
			targets = append(targets, team)
		case declare.ApplyDecide:
			waiting = append(waiting, team+" ("+s.Word()+")")
		case declare.ApplyUnreadable:
			broken = append(broken, team+": "+s.Detail)
		case declare.ApplyCurrent, declare.ApplyRemoved, declare.ApplyAbsent:
			// Nothing to apply, and nothing to decide.
		}
	}
	if len(broken) > 0 {
		o.Term.PrintError("these teams' entries cannot be read, so nothing was applied: " + strings.Join(broken, " ") + ".")
		return nil, term.ExitFailure, true
	}
	if len(waiting) > 0 {
		o.Term.Printf("Left alone, as they need your decision (ccy-teams remove <team>, or declare them again): %s.\n", strings.Join(waiting, " "))
	}
	if len(targets) == 0 {
		o.Term.Printf("No team is out of date or waiting to be built.\n")
		return nil, term.ExitOK, true
	}
	return targets, term.ExitOK, false
}

// clientGroups is the named teams by the Matrix client each opens in, read from the host_vars
// now; a failure has been said.
func (o *Ops) clientGroups(ctx context.Context, teams []string) ([]clientGroup, error) {
	clients, err := o.Declare.MatrixClients(ctx)
	if err != nil {
		o.childExit(err)
		return nil, errOpFailed
	}
	groups, err := byClient(clients, teams)
	if err != nil {
		o.Term.PrintError(err.Error())
		return nil, errOpFailed
	}
	return groups, nil
}

// runElementPlay is RunElementPlay inside the hold: each team's launcher is the one of the
// client it opens in (Plan 00254 Task 6.2), as the play writes only that one.
func (o *Ops) runElementPlay(ctx context.Context, teams []string) error {
	groups, err := o.clientGroups(ctx, teams)
	if err != nil {
		return err
	}
	o.Term.Say("Running play-agent-bus-element.yml: it installs " + installWords(groups) + " (sudo) and writes " + setUpWords(groups) + ".")
	if err := o.elementPlay(ctx, notSetUp(groups, teams)); err != nil {
		return err
	}
	for _, g := range groups {
		for _, team := range g.teams {
			there, err := o.FileExists(o.Launcher(team, g.client))
			if err != nil {
				o.Term.PrintError("play-agent-bus-element.yml finished, but " + team + "'s " + g.client.Name + " launcher could not be looked at: " + err.Error() + ".")
				return errOpFailed
			}
			if !there {
				o.Term.PrintError("play-agent-bus-element.yml finished, but " + team + "'s " + g.client.Name + " launcher is not there.")
				return errOpFailed
			}
		}
	}
	return nil
}

// pruneElement is the Element play after a watched team was declared absent, inside the hold:
// the play removes the team's launcher, and its Element profile (Plan 00177 Task 11.4) but never
// its Lightning instance (DESIGN-client-choice.md), and the launcher of the client it opened in
// must then be gone. c is that client.
func (o *Ops) pruneElement(ctx context.Context, team string, c Client) error {
	if c == Lightning {
		o.Term.Say("Running play-agent-bus-element.yml: it removes " + team + "'s Lightning launcher; its Lightning instance is kept " +
			"(it may hold your signed-in session), for you to delete.")
	} else {
		o.Term.Say("Running play-agent-bus-element.yml: it removes " + team + "'s Element launcher and profile.")
	}
	if err := o.elementPlay(ctx, team+"'s "+c.Name+" launcher is still in the app menu"); err != nil {
		return err
	}
	there, err := o.FileExists(o.Launcher(team, c))
	if err != nil {
		o.Term.PrintError("play-agent-bus-element.yml finished, but " + team + "'s " + c.Name + " launcher could not be looked at: " + err.Error() + ".")
		return errOpFailed
	}
	if there {
		o.Term.PrintError("play-agent-bus-element.yml finished, but " + team + "'s " + c.Name + " launcher is still there.")
		return errOpFailed
	}
	return nil
}

// elementPlay runs play-agent-bus-element.yml in the hold; left says what is left undone when
// it does not run or fails.
func (o *Ops) elementPlay(ctx context.Context, left string) error {
	if err := o.checkPlay(o.Cfg.ElementPlay); err != nil {
		o.Term.PrintError(err.Error())
		return errOpFailed
	}
	files, env := o.held.Delegate()
	if files == nil {
		o.Term.PrintError(errPlayOutsideLock.Error() + ": play-agent-bus-element.yml.")
		return errOpFailed
	}
	hostVars, err := o.Cfg.PlayVars()
	if err != nil {
		o.Term.PrintError("play-agent-bus-element.yml did not run: " + err.Error() + ", so " + left + ".")
		return errOpFailed
	}
	_, err = o.Runner.Run(ctx, execx.Cmd{
		Name: o.Cfg.ElementPlay, Args: hostVars, Env: env, ExtraFiles: files, Stdin: o.Stdin, Stdout: o.Stdout, Stderr: o.Term.Err,
	})
	if err != nil && playStatus(err) == playlock.ExitBusy {
		o.Term.PrintError("play-agent-bus-element.yml did not run: it was refused the play lock (exit 75, above), which another play run took, " +
			"so " + left + ".")
		return errOpFailed
	}
	if err != nil {
		o.Term.PrintError("play-agent-bus-element.yml failed (above), so " + left + ".")
		return errOpFailed
	}
	return nil
}

// applyHeld is ApplyTeams inside the hold.
func (o *Ops) applyHeld(ctx context.Context, teams []string) error {
	if err := o.runPlay(ctx, teams); err != nil {
		if code := playStatus(err); code == playlock.ExitBusy {
			o.Term.PrintError("play-agent-bus.yml did not run: it was refused the play lock (exit 75, above), which another play run took. " +
				"Once that run has finished, ccy-teams apply " + strings.Join(teams, " ") + " applies it.")
		} else {
			o.Term.PrintError(fmt.Sprintf("play-agent-bus.yml failed (exit %d, above).", code))
		}
		return errOpFailed
	}
	status, err := o.Refresh(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", errOpFailed, err)
	}
	var behind []string
	for _, team := range teams {
		if status[team].State != declare.ApplyCurrent {
			behind = append(behind, team+" ("+status[team].Word()+")")
		}
	}
	if len(behind) > 0 {
		o.Term.PrintError("the play finished, but these teams are still not as declared: " + strings.Join(behind, " ") + ".")
		return errOpFailed
	}
	held, err := o.lxcHeldBack(teams)
	if err != nil {
		o.Term.PrintError("the play finished, but " + err.Error())
		return errOpFailed
	}
	watched, err := o.elementTeams(ctx, teams)
	if err != nil {
		o.childExit(err)
		return errOpFailed
	}
	if len(watched) > 0 {
		groups, err := o.clientGroups(ctx, watched)
		if err != nil {
			return err
		}
		if o.RunElementPlay(ctx, watched) != nil {
			o.Term.PrintError("the homeserver side is applied, but " + unsetWords(groups) + " is not; once the cause above is fixed, ccy-teams apply " +
				strings.Join(teams, " ") + " runs both again.")
			return errOpFailed
		}
	}
	if held > 0 {
		o.Term.Say(fmt.Sprintf("Applied: %s, with %d LXC member%s held back (above).", strings.Join(teams, " "), held, plural(held)))
		return nil
	}
	o.Term.Say("Applied: " + strings.Join(teams, " ") + ".")
	return nil
}

// lxcHeldBack says each LXC member the play skipped or deferred because its container was not
// running (SPEC-lxc-stopped-members.md L9), from the teams' member records; it is how many.
func (o *Ops) lxcHeldBack(teams []string) (int, error) {
	held := 0
	for _, team := range teams {
		rec, _, err := lxcrecord.Read(o.Cfg.AppliedDir, team)
		if err != nil {
			return 0, err
		}
		for _, item := range rec.HeldBack() {
			o.Term.Say(team + ": " + item.Label() + " " + item.Words())
			held++
		}
	}
	return held, nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
