package v2wizard

import (
	"context"
	"fmt"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

const takeDownText = "A take-down declares the team absent. The play then stops and disables its homeserver unit and removes " +
	"its firewall rules, drop-in, stamp and status record. Without a purge its data stays: a later state: present brings the team back " +
	"with its accounts and history."

const purgeText = "Purge too? The play then also cleans the homeserver's state and the team's root and control directories. " +
	"That cannot be undone: the team's history and accounts are gone."

// Remove is the guided take-down of a v2 team, in the two steps the declaration allows: it
// refuses a member of a team that is not declared present, so the team's LXC members are first
// declared absent (and the play retires them), then the team is declared absent with its members'
// entries dropped. Each step is a declaration change; the play is run by the person, and nothing
// is run from here.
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
	var live, retired []declare.LXCMember
	for _, m := range decl.LXC {
		switch {
		case m.Team != t.ID:
		case m.State == declare.StateAbsent:
			retired = append(retired, m)
		default:
			live = append(live, m)
		}
	}
	if len(live) > 0 {
		return w.finish(w.retireMembers(ctx, team, live))
	}
	return w.finish(w.takeDown(ctx, team, len(retired) > 0))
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
	_, err = w.Writer.Edit(func(d *declwrite.Doc) error {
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

func (w *Wizard) takeDown(ctx context.Context, team string, hadMembers bool) term.ExitCode {
	head := here(team, "Take down")
	if hadMembers {
		ran, err := w.Prompts.Confirm(ctx, head, "Team "+team+"'s LXC members are declared absent. Has the play run since, so they are retired?", false)
		if code, stop := w.asked(err); stop {
			return code
		}
		if !ran {
			w.say("Run the play first, so the members are retired; then run remove again.")
			w.next(team, false)
			return term.ExitOK
		}
	}
	yes, err := w.Prompts.Confirm(ctx, head, takeDownText+"\nTake team "+team+" down?", false)
	if code, stop := w.asked(err); stop {
		return code
	}
	if !yes {
		w.say("Nothing was written.")
		return term.ExitOK
	}
	purge, err := w.Prompts.Confirm(ctx, head, purgeText, false)
	if code, stop := w.asked(err); stop {
		return code
	}
	_, err = w.Writer.Edit(declareAbsent(team, purge))
	if err != nil {
		return w.refuse("nothing was written: %s", err.Error())
	}
	w.next(team, false)
	w.say("To bring the team back (without a purge), declare it state: present again.")
	return term.ExitOK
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
