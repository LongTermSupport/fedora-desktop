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
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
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

	// Status is a team's status record (found false: none) and Now the clock its expiry is read
	// by: the take-down asks them whether a team's LXC members are gone.
	Status func(paths.TeamID) (status.Record, bool, error)
	Now    func() time.Time
	// Destructive begins a flow whose every question starts on no key typed before it drew, and
	// answers the func that ends it; nil for none.
	Destructive func() func()
	// Locked runs fn in one hold of the play lock, which the declaration is written in, so a play
	// run or another ccy-teams write is not interleaved; nil for none (a test's).
	Locked func(ctx context.Context, purpose string, fn func(context.Context) error) error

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

// edit is declwrite's Edit in one hold of the play lock, with the comments the rewrite did not
// keep said to the person once it has written.
func (w *Wizard) edit(ctx context.Context, purpose string, fn func(*declwrite.Doc) error) (changed bool, err error) {
	writer := w.Writer
	var dropped []string
	writer.Dropped = func(c []string) { dropped = c }
	run := func(context.Context) error {
		changed, err = writer.Edit(fn)
		return err
	}
	if w.Locked == nil {
		err = run(ctx)
	} else {
		err = w.Locked(ctx, "ccy-teams: "+purpose, run)
	}
	if err == nil && len(dropped) > 0 {
		w.say("The rewrite dropped %d comment(s) the host_vars held on or inside the declaration blocks: %s.",
			len(dropped), strings.Join(dropped, " | "))
	}
	return changed, err
}

// next is what to do after a declaration is written: the play entry queued, and the host agent
// asked to run the repository's host-run route, which runs the whole queue. The approval is named
// when the change touches what the gate holds, as a separate step the owner takes; nothing here
// writes it.
func (w *Wizard) next(team string, gated bool) {
	w.say("The declaration is written to the host_vars. Nothing is applied yet.")
	w.say("Next: add %s to CLAUDE/Plan/meta-deploy.list if it is not queued, then ask the host agent (the owner where there is none) "+
		"to run ./CLAUDE/Plan/meta-deploy.bash. That runs every entry queued in that list, in order, not only this play, and the "+
		"teamchat play applies the declaration. ccy-teams runs no Ansible and queues nothing itself.", PlayFile)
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
