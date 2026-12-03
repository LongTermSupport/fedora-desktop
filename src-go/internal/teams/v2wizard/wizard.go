// Package v2wizard is the ccy-teams wizards over a teamchat (v2) team (Plan 00282 Task 2.6): edit
// a team's settings, create a team and rename it, add an LXC container's agent, and take a team
// down. Each asks, has every answer judged by the declaration's own reader (declwrite.Check), and
// writes the declaration through declwrite, the one writer of teamchat_teams and
// teamchat_lxc_members.
//
// A wizard never runs Ansible and never queues a host run: it ends by telling the person to run
// the play through the repository's host-run route. It never writes teamchat_approve_teams (the
// approval is a separate step) and never changes a team's coordinator, who may change which is an
// open owner decision.
package v2wizard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/flow"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// maxTries is how often a refused answer is asked again before the field is left as it was.
const maxTries = 3

// Prompts is how a wizard asks. Input and Confirm return ui.ErrCancelled when the person cancels;
// Pick returns the chosen option's index, or ui.ErrLeave for Esc or the back row.
type Prompts interface {
	Input(ctx context.Context, h ui.Heading, about, label, value string) (string, error)
	Confirm(ctx context.Context, h ui.Heading, question string, defaultYes bool) (bool, error)
	Pick(ctx context.Context, h ui.Heading, about string, options []string) (int, error)
}

// Containers is the host's LXC: the containers there are and who lives in a running one.
type Containers interface {
	Containers(ctx context.Context) (running, stopped []string, err error)
	Users(ctx context.Context, container string) ([]string, error)
}

// Wizard holds what every wizard uses; each is a field so a test stands in for it.
type Wizard struct {
	Writer  declwrite.Writer
	Prompts Prompts
	Lister  Containers
	// Ready makes root available for the container listing, saying why it is wanted; nil asks
	// for none (a test's).
	Ready func(ctx context.Context, why string) error
	// Stderr is where a wizard says what it did and what to do next.
	Stderr io.Writer

	// lost is the first failure to write to Stderr: a run that could not say what it did fails.
	lost error
}

// PlayFile is the play that applies a declaration; the person runs it, ccy-teams never does.
const PlayFile = v2decl.PlayFile

// say prints a line for the person.
func (w *Wizard) say(format string, a ...any) {
	if _, err := fmt.Fprintf(w.Stderr, format+"\n", a...); err != nil && w.lost == nil {
		w.lost = err
	}
}

// finish is code, or a failure when what the run said could not be written.
func (w *Wizard) finish(code term.ExitCode) term.ExitCode {
	if w.lost != nil && code == term.ExitOK {
		return term.ExitFailure
	}
	return code
}

// refuse says why nothing was done and is the failure exit.
func (w *Wizard) refuse(format string, a ...any) term.ExitCode {
	w.say("ccy-teams: "+format, a...)
	return term.ExitFailure
}

// declared is the team's entry as the file declares it now.
func (w *Wizard) declared(team string) (declare.Team, declare.Declaration, error) {
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return declare.Team{}, declare.Declaration{}, fmt.Errorf("%q is not a valid team id", team)
	}
	d, err := v2decl.Load(w.Writer.Path)
	if err != nil {
		return declare.Team{}, d, err
	}
	for _, t := range d.Teams {
		if t.ID == id {
			return t, d, nil
		}
	}
	return declare.Team{}, d, fmt.Errorf("team %s is not declared in teamchat_teams (a v1 team is changed from its own menu)", team)
}

// presentTeam is declared, refusing a team declared absent.
func (w *Wizard) presentTeam(team string) (declare.Team, declare.Declaration, error) {
	t, d, err := w.declared(team)
	if err == nil && t.State != declare.StatePresent {
		return t, d, fmt.Errorf("team %s is declared absent; it has nothing to change until it is declared present", team)
	}
	return t, d, err
}

// asked turns a prompt's error into an exit code: the person's cancel is ExitCancelled, said so.
func (w *Wizard) asked(err error) (term.ExitCode, bool) {
	switch {
	case err == nil:
		return term.ExitOK, false
	case isCancel(err):
		w.say("Cancelled; nothing was changed.")
		return term.ExitCancelled, true
	}
	return w.refuse("%s", err.Error()), true
}

func isCancel(err error) bool { return errors.Is(err, ui.ErrCancelled) || errors.Is(err, ui.ErrLeave) }

// here is the heading of a v2 wizard screen.
func here(team, step string) ui.Heading {
	crumbs := []string{}
	if team != "" {
		crumbs = append(crumbs, team)
	}
	return flow.Here(append(crumbs, step)...).About("teamchat (v2) team declaration")
}

// next is what to do after a declaration is written: the play through the repository's host-run
// route, and the approval when the change touches what the gate holds. The approval is named a
// separate step the owner takes; nothing here writes it.
func (w *Wizard) next(team string, gated bool) {
	w.say("The declaration is written to the host_vars. Nothing is applied yet.")
	w.say("Next: have the teamchat play (%s) run through the repository's host-run route, "+
		"./CLAUDE/Plan/meta-deploy.bash, from the checkout. ccy-teams runs no Ansible and queues nothing itself.", PlayFile)
	if gated {
		w.say("This change touches fields the approval gate holds (people, networks, trust, the team's existence or its LXC members). " +
			"Approving it is a separate step: the owner names the team in teamchat_approve_teams for the run that applies it. " +
			"ccy-teams never writes it.")
	} else {
		w.say("This change needs no approval: it touches no field the approval gate holds.")
	}
	w.say("ccy-teams apply %s afterwards shows what the play changed against what is declared.", team)
}

// list is a comma-separated answer as its items.
func list(answer string) []string {
	var out []string
	for _, p := range strings.Split(answer, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
