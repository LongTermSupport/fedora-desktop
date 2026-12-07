package ops

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

const (
	whyBackup   = "A backup is taken as root, by agent-bus-install."
	whyBackups  = "The backups are listed and restored as root, by agent-bus-install."
	whyUndecl   = "A team that is not declared is taken down as root, by agent-bus-install."
	choiceKeep  = "Take it down, keep its data"
	choicePurge = "Take it down and delete its data"
	choiceStay  = "Leave it running"

	removeExplanation = "Its homeserver and its backup timer stop: its agents and people can no longer reach it. " +
		"Its data (the room's whole history, the accounts, the backups) stays on this machine unless you choose to delete it, " +
		"which cannot be undone. There may be history in it worth keeping."
)

// backupNumber is how a backup is named on the command line.
var backupNumber = regexp.MustCompile(`^[1-9][0-9]*$`)

// explain prints text wrapped to the terminal, indented, before a question.
func (o *Ops) explain(ctx context.Context, text string, indent int) error {
	cols := 80
	if o.Width != nil {
		cols = o.Width(ctx)
	}
	if cols < 44 {
		cols = 80 // a width is only layout: with none to read, a common one serves
	}
	return o.Gum.Style(ctx, text, cols-4, indent)
}

// questionFailed is the exit for a gum question that did not answer.
func (o *Ops) questionFailed(err error) term.ExitCode {
	if errors.Is(err, ui.ErrCancelled) {
		return o.cancelled()
	}
	o.Term.PrintError(err.Error())
	return term.ExitFailure
}

// Remove is "ccy-teams remove <team>": take one team down, on a terminal, after saying what
// is lost: a backup first (yes by default), then down with its data kept, unless the human
// chooses to delete it and types the team's name. Never with --yes, never in bulk.
func (o *Ops) Remove(ctx context.Context, args []string) term.ExitCode {
	defer o.changed()
	if err := o.NeedCheckout(); err != nil {
		return term.ExitFailure
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return o.usageError("'remove' takes one team (and no --yes: it always asks).")
	}
	team := args[0]
	if !o.interactive() {
		return o.usageError("'remove' asks on a terminal, always: taking a team down is a human's decision.")
	}
	// Destructive: every question starts on no key typed before it drew (ui.Drain).
	defer o.Gum.Destructive()()
	if _, err := o.LookPath("gum"); err != nil {
		if !errors.Is(err, exec.ErrNotFound) {
			o.Term.PrintError(fmt.Sprintf("could not look for gum: %v", err))
			return term.ExitFailure
		}
		o.Term.PrintError("gum is not installed, and ccy-teams needs it here. playbooks/imports/play-claude-yolo.yml installs it; run that play and try again.")
		return term.ExitFailure
	}
	status, err := o.Refresh(ctx)
	if err != nil {
		return term.ExitFailure
	}
	s := status[team]
	switch s.State {
	case declare.ApplyAbsent, declare.ApplyRemoved, declare.ApplyUnbuilt:
		return o.usageError("team " + team + " is not built here; there is nothing to take down.")
	case declare.ApplyUnreadable:
		return o.usageError("team " + team + "'s entry cannot be read: " + s.Detail + ".")
	case declare.ApplyCurrent, declare.ApplyOutdated, declare.ApplyDecide:
		// Built here: it can be taken down.
	}
	if code, ok := o.heading(ctx, team); !ok {
		return code
	}
	stopped, code, ok := o.stoppedIn(team)
	if !ok {
		return code
	}
	if code, ok := o.backupFirst(ctx, team); !ok {
		return code
	}
	purge, code, ok := o.chooseFate(ctx, team)
	if !ok {
		return code
	}
	if s.Detail == "undeclared" {
		code, ok = o.takeDownUndeclared(ctx, team, purge)
	} else {
		code, ok = o.takeDownDeclared(ctx, team, purge)
	}
	if !ok {
		return code
	}
	return o.confirmDown(ctx, team, purge, stopped)
}

// stoppedIn is the team's stopped sessions (R36 review finding 3), asked while the team is up and
// its running sessions are off it: which system a session's teams are on is read from the team's
// status, which the take-down changes. A failure takes nothing down.
func (o *Ops) stoppedIn(team string) ([]string, term.ExitCode, bool) {
	if o.StoppedIn == nil {
		return nil, term.ExitOK, true
	}
	names, err := o.StoppedIn(team)
	if err != nil {
		o.Term.PrintError("the stopped sessions in " + team + " could not be found (" + err.Error() + "), so it was not taken down.")
		return nil, term.ExitFailure, false
	}
	return names, term.ExitOK, true
}

// sessionsOff is H29: the team's running sessions are offered to be taken off it first (each a
// session remove, so they keep running), and the team goes down only once none is left.
func (o *Ops) sessionsOff(ctx context.Context, team string) (term.ExitCode, bool) {
	if o.SessionsIn == nil {
		return term.ExitOK, true
	}
	in, err := o.SessionsIn(ctx, team)
	if err != nil {
		o.Term.PrintError("the sessions in " + team + " could not be found (" + err.Error() + "), so it was not taken down.")
		return term.ExitFailure, false
	}
	if len(in) == 0 {
		return term.ExitOK, true
	}
	yes, err := o.Gum.Confirm(ctx, takeDownHeading(team).Push("Sessions in it").About("team "+team+" · running in it: "+strings.Join(in, ", ")),
		"Take "+strings.Join(in, ", ")+" off "+team+" first? They keep running.", true)
	if err != nil {
		return o.questionFailed(err), false
	}
	if !yes {
		// A person's No is a decline, not a failure (Plan 00201 Task 2.29).
		o.Term.Printf("Nothing was changed: a team is taken down once no running session is in it.\n")
		return term.ExitOK, false
	}
	for _, session := range in {
		if !o.TakeOut(ctx, session, team) {
			o.Term.PrintError(session + " is still in " + team + ", so " + team + " was not taken down (the steps above say why).")
			return term.ExitFailure, false
		}
	}
	left, err := o.SessionsIn(ctx, team)
	if err != nil {
		o.Term.PrintError("the sessions in " + team + " could not be found again (" + err.Error() + "), so it was not taken down.")
		return term.ExitFailure, false
	}
	if len(left) > 0 {
		o.Term.PrintError(strings.Join(left, ", ") + " still in " + team + ", so it was not taken down.")
		return term.ExitFailure, false
	}
	return term.ExitOK, true
}

// heading is the team's running sessions taken off it first (H29), then the framed title and
// what taking the team down means.
func (o *Ops) heading(ctx context.Context, team string) (term.ExitCode, bool) {
	if code, ok := o.sessionsOff(ctx, team); !ok {
		return code, false
	}
	if err := o.Gum.Box(ctx, true, "Take team "+team+" down"); err != nil {
		o.Term.PrintError(err.Error())
		return term.ExitFailure, false
	}
	if err := o.explain(ctx, removeExplanation, 0); err != nil {
		o.Term.PrintError(err.Error())
		return term.ExitFailure, false
	}
	return term.ExitOK, true
}

// takeDownHeading is the heading of the questions that take team down.
func takeDownHeading(team string) ui.Heading { return flow.Here(team, "Take down") }

// restoreHeading is the heading of restore's step n (of 2) in team.
func restoreHeading(team string, n int, name, context string) ui.Heading {
	return flow.Here(team, "Restore").AtStep(n, 2, name).About(context)
}

// backupFirst offers a backup of the team before it goes, and takes it.
func (o *Ops) backupFirst(ctx context.Context, team string) (term.ExitCode, bool) {
	yes, err := o.Gum.Confirm(ctx, takeDownHeading(team).AtStep(1, 2, "Backup").About("team "+team), "Back "+team+" up first?", true)
	if err != nil {
		return o.questionFailed(err), false
	}
	if !yes {
		return term.ExitOK, true
	}
	if o.Sudo.Ready(ctx, whyBackup) != nil {
		return term.ExitFailure, false
	}
	if err := o.Bus.BackupNow(ctx, team); err != nil {
		o.childExit(err)
		o.Term.PrintError("the backup failed (above), so " + team + " was not taken down.")
		return term.ExitFailure, false
	}
	return term.ExitOK, true
}

// chooseFate asks what happens to the team and, for deletion, makes the person type its name.
// It starts on leaving the team running: no destructive answer is where the cursor starts.
func (o *Ops) chooseFate(ctx context.Context, team string) (bool, term.ExitCode, bool) {
	choice, err := o.Gum.Choose(ctx, takeDownHeading(team).AtStep(2, 2, "Its data").About("team "+team), "What happens to "+team+"?", choiceStay, []string{choiceStay, choiceKeep, choicePurge})
	if err != nil {
		return false, o.questionFailed(err), false
	}
	switch choice {
	case choiceKeep:
		return false, 0, true
	case choicePurge:
		typed, err := o.Gum.Input(ctx, takeDownHeading(team).AtStep(2, 2, "Its data").About("team "+team+" · "+choicePurge),
			"Type "+team+" to delete its data for good", "the team's name", "")
		if err != nil {
			return false, o.questionFailed(err), false
		}
		if typed != team {
			o.Term.Printf("That is not the team's name; nothing was changed.\n")
			return false, term.ExitFailure, false
		}
		return true, 0, true
	default:
		// Leaving it running is a decline, not a failure (Plan 00201 Task 2.29).
		o.Term.Printf("Nothing was changed.\n")
		return false, term.ExitOK, false
	}
}

// takeDownUndeclared stops a team the host_vars no longer declare, which the play cannot
// take: the installer does, as the play would.
func (o *Ops) takeDownUndeclared(ctx context.Context, team string, purge bool) (term.ExitCode, bool) {
	if o.Sudo.Ready(ctx, whyUndecl) != nil {
		return term.ExitFailure, false
	}
	if err := o.Bus.RemoveTeam(ctx, team, purge); err != nil {
		o.childExit(err)
		o.Term.PrintError(team + " was not taken down (above).")
		return term.ExitFailure, false
	}
	return term.ExitOK, true
}

// takeDownDeclared declares the team absent (purge marks its data for deletion), then runs
// the play that stops it, both in one hold of the play lock, so a wait for it that does not end
// in the lock leaves the team declared as it was. declare.py's own exit status is the status
// when it refuses.
func (o *Ops) takeDownDeclared(ctx context.Context, team string, purge bool) (term.ExitCode, bool) {
	var code term.ExitCode
	var ok bool
	err := o.Locked(ctx, "take team "+team+" down", func(ctx context.Context) error {
		code, ok = o.takeDownHeld(ctx, team, purge)
		return nil
	})
	if err != nil {
		o.Term.Printf("Nothing was changed: %s is still declared present and running.\n", team)
		return LockExit(err), false
	}
	return code, ok
}

func (o *Ops) takeDownHeld(ctx context.Context, team string, purge bool) (term.ExitCode, bool) {
	change, err := o.Declare.Remove(ctx, team, purge)
	if err != nil {
		return o.childExit(err), false
	}
	marker := "UNCHANGED"
	if change.Changed {
		marker = "CHANGED"
	}
	if _, err := fmt.Fprintf(o.Stdout, "%s\t%s\n", marker, change.Text); err != nil {
		o.Term.PrintError(err.Error())
		return term.ExitFailure, false
	}
	if o.runPlay(ctx, []string{team}) != nil {
		o.Term.PrintError(team + " is declared absent in " + o.home(o.Cfg.HostVars) +
			" but is still running; once the cause above is fixed, ccy-teams remove " + team + " runs the play again.")
		return term.ExitFailure, false
	}
	watched, werr := o.elementTeams(ctx, []string{team})
	if werr != nil {
		return o.childExit(werr), false
	}
	if len(watched) > 0 {
		groups, err := o.clientGroups(ctx, watched)
		if err != nil {
			return term.ExitFailure, false
		}
		// watched is elementTeams of this one team, so it holds team alone and makes one group.
		c := groups[0].client
		if o.pruneElement(ctx, team, c) != nil {
			o.Term.PrintError(team + " is down, but its " + c.Name + " launcher is not removed; once the cause above is fixed, " +
				"ccy-teams remove " + team + " runs both plays again.")
			return term.ExitFailure, false
		}
	}
	return term.ExitOK, true
}

// stillStopped is stopped less the sessions running in team now: they were found before the
// backup and fate questions and the play, so one may have been restored meanwhile, and a running
// session's record and keeper report are its own. Each such session is named, with the command
// that takes it off, and ok is false; so is a failure to read which sessions run, which leaves
// every one as it is.
func (o *Ops) stillStopped(ctx context.Context, team string, stopped []string) ([]string, bool) {
	if o.SessionsIn == nil || len(stopped) == 0 {
		return stopped, true
	}
	running, err := o.SessionsIn(ctx, team)
	if err != nil {
		o.Term.PrintError("Team " + team + " is down, but which of its stopped sessions " + strings.Join(stopped, ", ") +
			" started meanwhile could not be read (" + err.Error() + "), so none was taken off it.")
		return nil, false
	}
	ok := true
	var still []string
	for _, name := range stopped {
		if slices.Contains(running, name) {
			o.Term.PrintError(name + " started while " + team + " was taken down, so it was left as it is: take it off with ccy-teams session remove " +
				name + " " + team + ".")
			ok = false
			continue
		}
		still = append(still, name)
	}
	return still, ok
}

// confirmDown reads the stamps back: the team must now be removed, or gone altogether.
func (o *Ops) confirmDown(ctx context.Context, team string, purge bool, stopped []string) term.ExitCode {
	status, err := o.Refresh(ctx)
	if err != nil {
		return term.ExitFailure
	}
	if s := status[team]; s.State != declare.ApplyAbsent && s.State != declare.ApplyRemoved {
		o.Term.PrintError(team + " is still " + s.Word() + " after the play.")
		return term.ExitFailure
	}
	if purge {
		o.Term.Say("Team " + team + " is down and its data deleted.")
	} else {
		o.Term.Say("Team " + team + " is down; its data is kept in /var/lib/agent-bus/" + team + ".")
	}
	// Both steps run whatever the other does: the team is down, and a second remove is refused as
	// a team not built here, so nothing later would finish either.
	code := term.ExitOK
	stopped, ok := o.stillStopped(ctx, team, stopped)
	if !ok {
		code = term.ExitFailure
	}
	if o.TakeStoppedOff != nil && len(stopped) > 0 {
		if err := o.TakeStoppedOff(team, stopped); err != nil {
			o.Term.PrintError("Team " + team + " is down, but its stopped sessions could not all be taken off it: " + err.Error() +
				". Each session named still lists " + team + " in its record: a restore of it would join a team made again as " +
				team + ", so fix what is named, then take " + team + " out of that session's --teams before restoring it.")
			code = term.ExitFailure
		} else {
			o.Term.Say("The stopped sessions " + strings.Join(stopped, ", ") + " are taken off " + team +
				", so a restore does not rejoin a team made again as " + team + ".")
		}
	}
	if o.ForgetTeam != nil {
		if err := o.ForgetTeam(team); err != nil {
			o.Term.PrintError("Team " + team + " is down, but its seats' conversation records could not all be removed: " + err.Error())
			return term.ExitFailure
		}
		o.Term.Say("Its seats' conversation records are removed, so a team made again as " + team + " resumes nothing of this one.")
	}
	return code
}

// Backup is "ccy-teams backup <team>": a backup taken now, as root. The installer's own exit
// status is the status.
func (o *Ops) Backup(ctx context.Context, args []string) term.ExitCode {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return o.usageError("'backup' takes one team.")
	}
	if o.Sudo.Ready(ctx, whyBackup) != nil {
		return term.ExitFailure
	}
	if err := o.Bus.BackupNow(ctx, args[0]); err != nil {
		return o.childExit(err)
	}
	return term.ExitOK
}

// Restore is "ccy-teams restore <team> [<n>] [--yes]": put a backup back. Without a number
// the backups are listed (on stdout when there is no terminal to choose on, else a picker);
// without --yes a terminal confirms.
func (o *Ops) Restore(ctx context.Context, args []string) term.ExitCode {
	defer o.changed()
	req, code, ok := o.restoreArgs(args)
	if !ok {
		return code
	}
	// Destructive: every screen starts on no key typed before it drew (ui.Drain).
	defer o.Picker.Destructive()()
	if o.Sudo.Ready(ctx, whyBackups) != nil {
		return term.ExitFailure
	}
	if req.id == "" {
		if req.id, code, ok = o.chooseBackup(ctx, req.team); !ok {
			return code
		}
	}
	if !req.yes {
		if !o.interactive() {
			return o.usageError("a restore replaces the team's database and state: confirm it with --yes when there is no terminal.")
		}
		sure, err := o.Picker.Confirm(ctx, restoreHeading(req.team, 2, "Confirm", "team "+req.team+" · backup "+req.id),
			"Restore backup "+req.id+" of "+req.team+"? Its homeserver stops, and every message and change since that backup is lost.",
			"restore backup "+req.id, false)
		if err != nil {
			return o.childExit(err)
		}
		if !sure {
			o.Term.Printf("Nothing restored.\n")
			return term.ExitOK
		}
	}
	if err := o.Bus.Restore(ctx, req.team, req.id); err != nil {
		return o.childExit(err)
	}
	return term.ExitOK
}

// restoreReq is what restore was asked for: the team, the backup number if named, and
// whether --yes confirmed it.
type restoreReq struct {
	team, id string
	yes      bool
}

// restoreArgs reads the arguments of restore: --yes anywhere, then the team and the number.
func (o *Ops) restoreArgs(args []string) (restoreReq, term.ExitCode, bool) {
	var req restoreReq
	for _, a := range args {
		switch {
		case a == "--yes":
			req.yes = true
		case strings.HasPrefix(a, "-"):
			return req, o.usageError("unknown restore option '" + a + "'."), false
		case req.team == "":
			req.team = a
		case req.id == "":
			req.id = a
		default:
			return req, o.usageError("unexpected argument '" + a + "'."), false
		}
	}
	if req.team == "" {
		return req, o.usageError("'restore' needs a team."), false
	}
	if req.id != "" && !backupNumber.MatchString(req.id) {
		return req, o.usageError("a backup is named by its number; got '" + req.id + "'."), false
	}
	return req, 0, true
}

// chooseBackup lists the team's backups and has the person choose one. With no terminal the
// listing goes to stdout and the person is told to name one.
func (o *Ops) chooseBackup(ctx context.Context, team string) (string, term.ExitCode, bool) {
	backups, err := o.Bus.Backups(ctx, team)
	if err != nil {
		return "", o.childExit(err), false
	}
	if len(backups) == 0 {
		o.Term.PrintError("team " + team + " has no backup to restore.")
		return "", term.ExitFailure, false
	}
	if !o.interactive() {
		for _, b := range backups {
			if _, werr := fmt.Fprintf(o.Stdout, "BACKUP\t%s\t%s\n", b.ID, b.Time); werr != nil {
				o.Term.PrintError(werr.Error())
				return "", term.ExitFailure, false
			}
		}
		return "", o.usageError("name the backup to restore: ccy-teams restore " + team + " <n> --yes."), false
	}
	rows, tags := make([]string, 0, len(backups)), make([]string, 0, len(backups))
	for _, b := range backups {
		rows, tags = append(rows, fmt.Sprintf("Backup %-6s %s", b.ID, b.Time)), append(tags, b.ID)
	}
	picked, err := o.Picker.Pick(ctx, restoreHeading(team, 1, "Backup", "team "+team+" · "+strconv.Itoa(len(backups))+" backups"), ui.PickSpec{
		Title: "Restore " + team,
		Header: ui.Header("Enter choose   Esc or q exit",
			"The homeserver is stopped, the backup's database and state put back, and it is started again."),
		Rows: rows, Tags: tags,
	})
	if errors.Is(err, ui.ErrLeave) {
		o.Term.Printf("Nothing restored.\n")
		return "", term.ExitOK, false
	}
	if err != nil {
		o.Term.PrintError(err.Error())
		return "", term.ExitFailure, false
	}
	if picked.Tag == "" {
		o.Term.PrintError("the choice '" + picked.Row + "' names no backup.")
		return "", term.ExitFailure, false
	}
	return picked.Tag, term.ExitOK, true
}
