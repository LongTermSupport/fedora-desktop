package v2wizard

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/v2decl"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// firstPort is where the port offered for a new team starts when the file declares none.
const firstPort = 8448

// draft is a new team as far as it is answered. A field not yet answered holds a value that
// passes, so each answer is judged alone by the declaration's own reader.
type draft struct {
	id, name, description, url, org string
	// named is the id the run was started with, offered as the id's default.
	named                   string
	port                    int
	humans, networks, repos []string
	done                    map[string]bool
	needURL                 bool
}

func (d *draft) entry() declwrite.Entry {
	e := declwrite.NewEntry()
	e.SetString("team", d.id)
	if d.name != "" {
		e.SetString("name", d.name)
	}
	e.SetString("state", string(declare.StatePresent))
	e.SetInt("port", d.port)
	e.SetString("description", d.text("description", d.description, "A new team."))
	e.SetStrings("networks", d.networks)
	if d.needURL {
		e.SetString("url", d.text("url", d.url, "https://192.0.2.10:"+strconv.Itoa(d.port)))
	}
	humans := d.humans
	if !d.done["humans"] {
		humans = []string{"person"}
	}
	e.SetStrings("humans", humans)
	trust := e.Sub("trust")
	trust.SetString("kind", "github")
	org, repos := d.org, d.repos
	switch {
	case !d.done["org"]:
		org = "placeholder-org"
	case org == "" && !d.done["repos"]:
		repos = []string{"placeholder-org/placeholder"}
	}
	setOrUnset(trust, "org", org)
	applyRepos(e, strings.Join(repos, ","))
	return e
}

func (d *draft) text(key, value, placeholder string) string {
	if d.done[key] {
		return value
	}
	return placeholder
}

// question is one thing a new team is asked: how its answer is taken into the draft.
type question struct {
	key, label, about string
	def               func(*draft) string
	take              func(*draft, string) error
	skip              func(*draft) bool
}

var questions = []question{
	{
		key: "id", label: "Team id", about: "1 to 22 characters: a lower-case letter, then lower-case letters, digits or hyphens. " +
			"It never changes; the display name can.",
		def:  func(d *draft) string { return d.named },
		take: func(d *draft, a string) error { d.id = a; return nil },
	},
	{
		key: "name", label: "Display name", about: "Optional: the name shown for the team. Empty uses the id.",
		take: func(d *draft, a string) error {
			if a == d.id {
				a = ""
			}
			d.name = a
			return nil
		},
	},
	{
		key: "description", label: "Description", about: "What the team is for: 1 to 120 characters on one line.",
		take: func(d *draft, a string) error { d.description = a; return nil },
	},
	{
		key: "humans", label: "People", about: "The people of the team, by Element user name; 1 to 16." + commas,
		take: func(d *draft, a string) error { d.humans = list(a); return nil },
	},
	{
		key: "port", label: "Port", about: "The port the team's homeserver listens on; each team has its own.",
		def: func(d *draft) string { return strconv.Itoa(d.port) },
		take: func(d *draft, a string) error {
			n, err := strconv.Atoi(a)
			if err != nil {
				return errors.New("the port is a number")
			}
			d.port = n
			return nil
		},
	},
	{
		key: "networks", label: "Networks", about: "Networks besides this machine that may reach the homeserver, as CIDR; 0 to 32." + commas,
		take: func(d *draft, a string) error { d.networks = list(a); return nil },
	},
	{
		key: "url", label: "URL", about: "The members' base URL, with the port: the host_vars declares no teamchat_address, so each team names its own.",
		skip: func(d *draft) bool { return !d.needURL },
		take: func(d *draft, a string) error { d.url = a; return nil },
	},
	{
		key: "org", label: "GitHub owner", about: "The GitHub owner (an organisation or a user) whose every repository the team trusts. " +
			"Empty for none; the team then needs a repository listed.",
		take: func(d *draft, a string) error { d.org = a; return nil },
	},
	{
		key: "repos", label: "Repositories", about: "Repositories the team trusts besides its owner's, as OWNER/REPO." + commas,
		take: func(d *draft, a string) error { d.repos = list(a); return nil },
	},
}

// Create is the v2 team wizard: the questions, each judged as it is answered, then the entry
// added to teamchat_teams. It never sets a coordinator.
func (w *Wizard) Create(ctx context.Context) term.ExitCode { return w.CreateNamed(ctx, "") }

// CreateNamed is Create with name offered as the team's id (the `ccy --teams` chooser's
// "Create team <name> now"); an empty name offers none.
func (w *Wizard) CreateNamed(ctx context.Context, name string) term.ExitCode {
	decl, err := v2decl.Load(w.Writer.Path)
	if err != nil {
		return w.refuse("the host_vars %s is not a valid declaration, so a team is not added to it: %s", w.Writer.Path, err.Error())
	}
	d := &draft{named: name, port: nextPort(decl), done: map[string]bool{}, needURL: decl.Address == ""}
	for _, q := range questions {
		if q.skip != nil && q.skip(d) {
			continue
		}
		if code, stop := w.ask(ctx, d, q); stop {
			return w.finish(code)
		}
	}
	lines := []string{
		"A new team to write to the host_vars:", "  id " + d.id, "  display name " + orNone(d.name),
		"  people " + strings.Join(d.humans, ", "), "  port " + strconv.Itoa(d.port), "  networks " + orNone(strings.Join(d.networks, ", ")),
		"  GitHub owner " + orNone(d.org), "  repositories " + orNone(strings.Join(d.repos, ", ")),
		"It has no coordinator: who may change that is an open owner decision, so it is declared by hand.",
	}
	yes, err := w.Prompts.Confirm(ctx, here("", "Create").About("new team "+d.id), strings.Join(lines, "\n")+"\nWrite it?", true)
	if code, stop := w.asked(err); stop {
		return w.finish(code)
	}
	if !yes {
		w.say("Nothing was written.")
		return w.finish(term.ExitOK)
	}
	if _, err := w.edit(ctx, "create team "+d.id, func(doc *declwrite.Doc) error { return doc.AddTeam(d.entry()) }); err != nil {
		return w.refuse("nothing was written: %s", err.Error())
	}
	w.next(d.id, true)
	return w.finish(term.ExitOK)
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

// nextPort is the port after the highest a declared team has, or the first when none has one.
func nextPort(d declare.Declaration) int {
	port := firstPort - 1
	for _, t := range d.Teams {
		port = max(port, t.Port)
	}
	return port + 1
}

// ask puts the question to the person until the declaration accepts the answer, maxTries at
// most; stop is whether the run ends, with code.
func (w *Wizard) ask(ctx context.Context, d *draft, q question) (term.ExitCode, bool) {
	value := ""
	if q.def != nil {
		value = q.def(d)
	}
	for range maxTries {
		answer, err := w.Prompts.Input(ctx, here("", "Create").About("new team "+d.id), q.about, q.label, value)
		if code, stop := w.asked(err); stop {
			return code, true
		}
		answer = strings.TrimSpace(answer)
		if answer == "" && q.def != nil {
			answer = q.def(d)
		}
		trial := *d
		trial.done = map[string]bool{q.key: true}
		for k := range d.done {
			trial.done[k] = true
		}
		if err := q.take(&trial, answer); err != nil {
			w.say("%s was refused: %s", q.label, err.Error())
			value = answer
			continue
		}
		if err := w.Writer.Check(func(doc *declwrite.Doc) error { return doc.AddTeam(trial.entry()) }); err != nil {
			w.say("%s was refused: %s", q.label, err.Error())
			value = answer
			continue
		}
		trial.done[q.key] = true
		*d = trial
		return term.ExitOK, false
	}
	w.say("Giving up after %d tries; nothing was changed.", maxTries)
	return term.ExitFailure, true
}

// Rename changes a team's display name, which is all a name is: the id never changes. An empty
// name asks for it.
func (w *Wizard) Rename(ctx context.Context, team, name string) term.ExitCode {
	t, _, err := w.presentTeam(team)
	if err != nil {
		return w.refuse("%s", err.Error())
	}
	if name == "" {
		name, err = w.Prompts.Input(ctx, here(team, "Rename"), settings[0].about, settings[0].label, t.Name)
		if code, stop := w.asked(err); stop {
			return w.finish(code)
		}
		name = strings.TrimSpace(name)
	}
	changed, err := w.edit(ctx, "rename team "+team, func(doc *declwrite.Doc) error {
		e, ok := doc.Team(team)
		if !ok {
			return fmt.Errorf("team %s is no longer declared", team)
		}
		settings[0].apply(e, name)
		return nil
	})
	if err != nil {
		return w.refuse("nothing was written: %s", err.Error())
	}
	if !changed {
		w.say("The display name of team %s is already that; nothing was written.", team)
		return w.finish(term.ExitOK)
	}
	w.next(team, false)
	return w.finish(term.ExitOK)
}
