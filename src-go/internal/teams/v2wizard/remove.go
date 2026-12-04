package v2wizard

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const takeDownText = "A take-down declares the team absent. The play then stops and disables its homeserver unit and removes " +
	"its firewall rules, drop-in, stamp and status record. Without a purge its data stays: a later state: present brings the team back " +
	"with its accounts and history. The team's Element profile entry (teamchat_element_teams) and its LXC member entries are " +
	"dropped from the host_vars with it, and declaring the team present again does not bring those back."

const purgeText = "Purge too? The play then also cleans the homeserver's state and the team's root and control directories. " +
	"That cannot be undone: the team's history and accounts are gone."

// Remove is the guided take-down of a v2 team, in the two steps the declaration allows: it
// refuses a member of a team that is not declared present, so the team's LXC members are first
// declared absent (and the play retires them), then the team is declared absent with its members'
// entries dropped, once the status record shows the members gone. Each step is a declaration
// change; the play is run by the person, and nothing is run from here. Every question starts on
// no key typed before it drew.
func (w *Wizard) Remove(ctx context.Context, team string) term.ExitCode {
	t, decl, err := w.declared(team)
	if err != nil {
		return w.refuse("%s", err.Error())
	}
	if t.State == declare.StateAbsent {
		w.say("Team %s is already declared absent. If it is still built, run the play to take it down.", team)
		w.next(team, false)
		return w.finish(term.ExitOK)
	}
	if w.Destructive != nil {
		defer w.Destructive()()
	}
	var live []declare.LXCMember
	for _, m := range decl.LXC {
		if m.Team == t.ID && m.State != declare.StateAbsent {
			live = append(live, m)
		}
	}
	if len(live) > 0 {
		return w.finish(w.retireMembers(ctx, team, live))
	}
	return w.finish(w.takeDown(ctx, t))
}

func (w *Wizard) retireMembers(ctx context.Context, team string, live []declare.LXCMember) term.ExitCode {
	names := make([]string, len(live))
	for i, m := range live {
		names[i] = m.User.String() + "@" + m.Container + " (seat " + fmt.Sprint(m.Seat) + ")"
	}
	q := "Team " + team + " has LXC members: " + strings.Join(names, ", ") + ".\n" +
		"A team cannot be declared absent while members are declared for it, so they come first: declare each absent now, " +
		"run the play to retire them, then run remove again for the team itself.\nDeclare them absent?"
	yes, err := w.Prompts.Confirm(ctx, here(team, "Take down"), q, false)
	if code, stop := w.asked(err); stop {
		return code
	}
	if !yes {
		w.say("Nothing was written.")
		return term.ExitOK
	}
	_, err = w.edit(ctx, "declare team "+team+"'s LXC members absent", func(d *declwrite.Doc) error {
		for _, e := range d.LXC() {
			if e.Text("team") == team {
				e.SetString("state", string(declare.StateAbsent))
			}
		}
		return nil
	})
	if err != nil {
		return w.refuse("nothing was written: %s", err.Error())
	}
	w.next(team, false)
	w.say("Then run remove again to declare the team itself absent.")
	return term.ExitOK
}

// membersGone is nil when the team's status record shows no LXC member of it still there, or no
// record holds it; a member parked or retired is gone. A record past its expiry or one that
// cannot be read proves nothing, so it is an error.
func (w *Wizard) membersGone(id paths.TeamID) error {
	if w.Status == nil || w.Now == nil {
		return errors.New("no status record source is wired, so it is not known that the team's LXC members are gone")
	}
	rec, found, err := w.Status(id)
	if err != nil {
		return fmt.Errorf("the status record of team %s could not be read, so it is not known whether its LXC members have left: %w", id, err)
	}
	if !found {
		return nil
	}
	if w.Now().UnixMilli() >= rec.ExpiresMS {
		return fmt.Errorf("the status record of team %s is past its expiry, so it does not show that its LXC members are gone: "+
			"run the play and let a health check refresh it, then run remove again", id)
	}
	var there []string
	for _, m := range rec.Members {
		if m.Kind == status.KindLXC && m.State != "retired" && m.State != "parked" {
			there = append(there, m.Handle+" ("+m.State+")")
		}
	}
	if len(there) > 0 {
		return fmt.Errorf("the status record still holds LXC members of team %s: %s; run the play to retire them and let a health "+
			"check refresh the record, then run remove again", id, strings.Join(there, ", "))
	}
	return nil
}

// typedName is whether the person typed the team's name when asked, in maxTries.
func (w *Wizard) typedName(ctx context.Context, team, why string) (bool, term.ExitCode) {
	head := here(team, "Take down")
	for range maxTries {
		answer, err := w.Prompts.Input(ctx, head, why+" Type the team's name, "+team+", to go ahead; Esc cancels.", "Team name", "")
		if code, stop := w.asked(err); stop {
			return false, code
		}
		if strings.TrimSpace(answer) == team {
			return true, term.ExitOK
		}
		w.say("That is not the team's name (%s).", team)
	}
	return false, term.ExitOK
}

func (w *Wizard) takeDown(ctx context.Context, t declare.Team) term.ExitCode {
	team := t.ID.String()
	head := here(team, "Take down")
	if err := w.membersGone(t.ID); err != nil {
		return w.refuse("%s", err.Error())
	}
	yes, err := w.Prompts.Confirm(ctx, head, takeDownText+"\nTake team "+team+" down?", false)
	if code, stop := w.asked(err); stop {
		return code
	}
	if !yes {
		w.say("Nothing was written.")
		return term.ExitOK
	}
	if ok, code := w.typedName(ctx, team, "The take-down is declared once the name is typed."); !ok {
		return w.declined(code)
	}
	purge, err := w.Prompts.Confirm(ctx, head, purgeText, false)
	if code, stop := w.asked(err); stop {
		return code
	}
	if purge {
		if ok, code := w.typedName(ctx, team, "A purge cannot be undone."); !ok {
			return w.declined(code)
		}
	}
	if _, err = w.edit(ctx, "declare team "+team+" absent", declareAbsent(team, purge)); err != nil {
		return w.refuse("nothing was written: %s", err.Error())
	}
	w.next(team, false)
	w.say("Declaring team %s present again brings it back (its data stays unless purged), but not what the take-down dropped: "+
		"re-add its LXC members with ccy-teams lxc-add, and its Element entry by adding \"- team: %s\" to teamchat_element_teams by hand. "+
		"That is not brought back.", team, team)
	return term.ExitOK
}

// declined is the end of a question the person did not go through with: a cancel keeps its code,
// anything else is the nothing-written exit.
func (w *Wizard) declined(code term.ExitCode) term.ExitCode {
	if code == term.ExitCancelled {
		return code
	}
	w.say("Nothing was written.")
	return term.ExitOK
}

// lookReaderOf refuses a take-down of a team another team's lightning_look_from names: that
// declaration is its owner's to change, not this edit's, and the declaration would refuse it anyway.
func lookReaderOf(d *declwrite.Doc, team string) error {
	for _, el := range d.Element() {
		if el.Text("team") != team && el.Text("lightning_look_from") == team {
			return fmt.Errorf("team %s takes its Lightning look from %s (lightning_look_from in "+
				"teamchat_element_teams): change or remove that key first, then take %s down",
				el.Text("team"), team, team)
		}
	}
	return nil
}

// declareAbsent is the edit that declares a team absent, with or without a purge, and drops the
// entries of its LXC members and its Element profile: the declaration refuses both for a team that
// is not present.
func declareAbsent(team string, purge bool) func(*declwrite.Doc) error {
	return func(d *declwrite.Doc) error {
		e, ok := d.Team(team)
		if !ok {
			return fmt.Errorf("team %s is no longer declared", team)
		}
		if err := lookReaderOf(d, team); err != nil {
			return err
		}
		e.SetString("state", string(declare.StateAbsent))
		if purge {
			e.SetBool("purge", true)
		} else {
			e.Unset("purge")
		}
		for _, m := range d.LXC() {
			if m.Text("team") == team {
				d.DropLXC(m)
			}
		}
		for _, el := range d.Element() {
			if el.Text("team") == team {
				d.DropElement(el)
			}
		}
		return nil
	}
}
