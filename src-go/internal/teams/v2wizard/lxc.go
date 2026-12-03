package v2wizard

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// member is an LXC member as far as it is answered; the seat and the two flags have values that
// pass until they are asked.
type member struct {
	team, container, user, checkout string
	seat                            int
	humanText, service              bool
}

func (m member) entry() declwrite.Entry {
	e := declwrite.NewEntry()
	e.SetString("team", m.team)
	e.SetString("container", m.container)
	e.SetString("user", m.user)
	e.SetString("checkout", m.checkout)
	e.SetInt("seat", m.seat)
	if !m.humanText {
		e.SetBool("human_text", false)
	}
	if m.service {
		e.SetBool("service", true)
	}
	return e
}

func (m member) label() string { return m.user + "@" + m.container }

func (m member) heading(step string) ui.Heading {
	return here(m.team, "Add LXC member").Push(step).About("team " + m.team + " · container " + m.container + " · user " + m.user)
}

// LXCAdd declares an agent user of a running LXC container as a member of a v2 team: the
// container and user chosen from the host's, the checkout and seat asked, each answer judged by
// the declaration's own reader. The play joins the member; nothing is run in the container.
func (w *Wizard) LXCAdd(ctx context.Context, team string) term.ExitCode {
	t, decl, err := w.presentTeam(team)
	if err != nil {
		return w.refuse("%s", err.Error())
	}
	if w.Ready != nil {
		if err := w.Ready(ctx, "LXC here is rootful, so listing the containers and reading who lives in one is done as root."); err != nil {
			return w.refuse("%s", err.Error())
		}
	}
	running, stopped, err := w.Lister.Containers(ctx)
	if err != nil {
		return w.refuse("the LXC containers could not be listed: %s", err.Error())
	}
	if len(running) == 0 {
		return w.refuse("no LXC container is running%s; start the one to add, then run this again.", stoppedNote(stopped))
	}
	if len(stopped) > 0 {
		w.say("Not offered, as they are not running: %s.", strings.Join(stopped, ", "))
	}
	m := member{team: t.ID.String(), seat: 1}
	if code, stop := w.pickContainerAndUser(ctx, &m, running); stop {
		return w.finish(code)
	}
	if code, stop := w.askCheckout(ctx, &m, decl.LXC); stop {
		return w.finish(code)
	}
	if code, stop := w.askSeat(ctx, &m); stop {
		return w.finish(code)
	}
	for _, flag := range []struct {
		step, question string
		to             *bool
		def            bool
	}{
		{"Talks to people", "May " + m.label() + " talk to the team's people (human_text)?", &m.humanText, true},
		{"Service", "Keep a supervised session for " + m.label() + " running in the container (service)?", &m.service, false},
	} {
		yes, err := w.Prompts.Confirm(ctx, m.heading(flag.step), flag.question, flag.def)
		if code, stop := w.asked(err); stop {
			return w.finish(code)
		}
		*flag.to = yes
	}
	return w.finish(w.writeMember(ctx, m))
}

func stoppedNote(stopped []string) string {
	if len(stopped) == 0 {
		return ""
	}
	return " (stopped: " + strings.Join(stopped, ", ") + ")"
}

func (w *Wizard) pickContainerAndUser(ctx context.Context, m *member, running []string) (term.ExitCode, bool) {
	at, err := w.Prompts.Pick(ctx, m.heading("Container"), "The running container the agent lives in.", running)
	if code, stop := w.asked(err); stop {
		return code, true
	}
	m.container = running[at]
	users, err := w.Lister.Users(ctx, m.container)
	if err != nil {
		return w.refuse("the users of %s could not be listed: %s", m.container, err.Error()), true
	}
	if len(users) == 0 {
		return w.refuse("no agent user was found in %s.", m.container), true
	}
	at, err = w.Prompts.Pick(ctx, m.heading("User"), "Who runs the seat; the user is not part of the member's name.", users)
	if code, stop := w.asked(err); stop {
		return code, true
	}
	m.user = users[at]
	return term.ExitOK, false
}

func (w *Wizard) askCheckout(ctx context.Context, m *member, declared []declare.LXCMember) (term.ExitCode, bool) {
	about := "Where the agent's repository is checked out, inside the container: its top directory, an absolute path. " +
		"The play reads it from the host's side; it is not looked at here."
	return w.askLoop(ctx, m, "Checkout", about, "", func(t *member, answer string) error {
		t.checkout, t.seat = answer, nextSeat(declared, member{team: t.team, container: t.container, checkout: answer})
		return nil
	})
}

func (w *Wizard) askSeat(ctx context.Context, m *member) (term.ExitCode, bool) {
	about := "The member's seat in this container and checkout, 1 to 9999: a coordinator and a worker on one checkout take a seat each."
	return w.askLoop(ctx, m, "Seat", about, strconv.Itoa(m.seat), func(t *member, answer string) error {
		n, err := strconv.Atoi(answer)
		if err != nil {
			return errors.New("the seat is a number")
		}
		t.seat = n
		return nil
	})
}

// askLoop asks until take accepts the answer and the declaration accepts the member, maxTries at
// most.
func (w *Wizard) askLoop(ctx context.Context, m *member, label, about, value string, take func(*member, string) error) (term.ExitCode, bool) {
	for range maxTries {
		answer, err := w.Prompts.Input(ctx, m.heading(label), about, label, value)
		if code, stop := w.asked(err); stop {
			return code, true
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			answer = value
		}
		trial := *m
		if err := take(&trial, answer); err != nil {
			w.say("%s was refused: %s", label, err.Error())
			value = answer
			continue
		}
		if err := w.Writer.Check(func(d *declwrite.Doc) error { d.AddLXC(trial.entry()); return nil }); err != nil {
			w.say("%s was refused: %s", label, err.Error())
			value = answer
			continue
		}
		*m = trial
		return term.ExitOK, false
	}
	w.say("Giving up after %d tries; nothing was changed.", maxTries)
	return term.ExitFailure, true
}

// nextSeat is the seat after the highest the declared members of the same team, container and
// checkout have, or 1.
func nextSeat(members []declare.LXCMember, m member) int {
	seat := 0
	for _, e := range members {
		if e.Team.String() == m.team && e.Container == m.container && e.Checkout == m.checkout {
			seat = max(seat, e.Seat)
		}
	}
	return seat + 1
}

func (w *Wizard) writeMember(ctx context.Context, m member) term.ExitCode {
	lines := []string{
		"A new LXC member of team " + m.team + " to write to the host_vars:",
		"  " + m.label() + ", checkout " + m.checkout + ", seat " + strconv.Itoa(m.seat),
		"  talks to the people: " + yesNo(m.humanText) + "; supervised session: " + yesNo(m.service),
		"Its handle is made by the play; nothing runs in the container from here.",
	}
	yes, err := w.Prompts.Confirm(ctx, m.heading("Write"), strings.Join(lines, "\n")+"\nWrite it?", true)
	if code, stop := w.asked(err); stop {
		return code
	}
	if !yes {
		w.say("Nothing was written.")
		return term.ExitOK
	}
	if _, err := w.edit(ctx, "add LXC member "+m.label()+" to team "+m.team, func(d *declwrite.Doc) error { d.AddLXC(m.entry()); return nil }); err != nil {
		return w.refuse("nothing was written: %s", err.Error())
	}
	w.next(m.team, true)
	return term.ExitOK
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
