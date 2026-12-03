package v2wizard

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/declwrite"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/ui"
)

// setting is one field of a team's declaration the screen edits: what v1's settings screen
// edits, under the name v2 gives it. gated is whether the approval gate holds the field.
type setting struct {
	key, label, about string
	gated             bool
	current           func(declare.Team) string
	apply             func(e declwrite.Entry, answer string)
}

const commas = " Separate several with commas."

// settings are the editable fields, in the order the screen lists them. The fields v1 had that v2
// has none of (listen addresses, the server name, the forge API, removed people) are not here; a
// team's id, port and server name never change (a new one is a new team).
var settings = []setting{
	{
		key: "name", label: "Display name", about: "The name shown for the team; the id never changes. Empty uses the id.",
		current: func(t declare.Team) string { return t.Name },
		apply:   func(e declwrite.Entry, a string) { setOrUnset(e, "name", a) },
	},
	{
		key: "description", label: "Description", about: "What the team is for: 1 to 120 characters on one line.",
		current: func(t declare.Team) string { return t.Description },
		apply:   func(e declwrite.Entry, a string) { e.SetString("description", a) },
	},
	{
		key: "humans", label: "People", gated: true, about: "The people of the team, by Element user name; 1 to 16." + commas,
		current: func(t declare.Team) string { return strings.Join(t.Humans, ", ") },
		apply:   func(e declwrite.Entry, a string) { e.SetStrings("humans", list(a)) },
	},
	{
		key: "networks", label: "Networks", gated: true,
		about:   "Networks besides this machine that may reach the homeserver, as CIDR (192.0.2.0/24); 0 to 32." + commas,
		current: func(t declare.Team) string { return strings.Join(t.Networks, ", ") },
		apply:   func(e declwrite.Entry, a string) { e.SetStrings("networks", list(a)) },
	},
	{
		key: "org", label: "GitHub owner", gated: true,
		about:   "The GitHub owner (an organisation or a user) whose every repository the team trusts. Empty for none.",
		current: func(t declare.Team) string { return t.Trust.Org },
		apply:   func(e declwrite.Entry, a string) { setOrUnset(e.Sub("trust"), "org", a) },
	},
	{
		key: "repos", label: "Repositories", gated: true,
		about: "Repositories the team trusts besides its owner's, as OWNER/REPO; branches already listed for one are kept." + commas,
		current: func(t declare.Team) string {
			names := make([]string, len(t.Trust.Repos))
			for i, r := range t.Trust.Repos {
				names[i] = r.Repo
			}
			return strings.Join(names, ", ")
		},
		apply: applyRepos,
	},
	{
		key: "exclude", label: "Excluded repositories", gated: true,
		about:   "Repositories of the GitHub owner the team never trusts, by name without the owner." + commas,
		current: func(t declare.Team) string { return strings.Join(t.Trust.Exclude, ", ") },
		apply:   func(e declwrite.Entry, a string) { setList(e.Sub("trust"), "exclude", a) },
	},
	{
		key: "path_prefixes", label: "Path limit", gated: true,
		about:   "The only folders a trusted reference may point at; empty for any path." + commas,
		current: func(t declare.Team) string { return strings.Join(t.Trust.PathPrefixes, ", ") },
		apply:   func(e declwrite.Entry, a string) { setList(e.Sub("trust"), "path_prefixes", a) },
	},
}

func setOrUnset(e declwrite.Entry, key, answer string) {
	if answer == "" {
		e.Unset(key)
		return
	}
	e.SetString(key, answer)
}

func setList(e declwrite.Entry, key, answer string) {
	if items := list(answer); len(items) > 0 {
		e.SetStrings(key, items)
		return
	}
	e.Unset(key)
}

// applyRepos is the repositories as typed, each one already listed keeping its entry (and so its
// branches).
func applyRepos(e declwrite.Entry, answer string) {
	trust := e.Sub("trust")
	old := trust.Items("repos")
	var items []declwrite.Entry
	for _, name := range list(answer) {
		at := slices.IndexFunc(old, func(o declwrite.Entry) bool { return strings.EqualFold(o.Text("repo"), name) })
		if at >= 0 {
			items = append(items, old[at])
			continue
		}
		fresh := declwrite.NewEntry()
		fresh.SetString("repo", name)
		items = append(items, fresh)
	}
	if len(items) == 0 {
		trust.Unset("repos")
		return
	}
	trust.SetItems("repos", items)
}

// settingsRun is one visit to a team's settings: the team as declared, and the answers not yet
// written, by field.
type settingsRun struct {
	w       *Wizard
	team    string
	was     declare.Team
	pending map[string]string
}

// Settings is a v2 team's settings screen: each field asked and judged by the declaration's own
// reader, then written in one edit, with what to do next.
func (w *Wizard) Settings(ctx context.Context, team string) term.ExitCode {
	t, _, err := w.presentTeam(team)
	if err != nil {
		return w.refuse("%s", err.Error())
	}
	s := &settingsRun{w: w, team: team, was: t, pending: map[string]string{}}
	return w.finish(s.run(ctx))
}

const (
	rowCoordinator = "Coordinator"
	rowSave        = "Save and write"
	rowDiscard     = "Discard changes and leave"
)

func (s *settingsRun) heading(step string) ui.Heading {
	return here(s.team, "Settings").Push(step).About("team " + s.team + " · " + s.waiting())
}

func (s *settingsRun) waiting() string {
	switch n := len(s.pending); n {
	case 0:
		return "no changes waiting"
	case 1:
		return "1 change waiting for Save"
	default:
		return strconv.Itoa(n) + " changes waiting for Save"
	}
}

func (s *settingsRun) value(f setting) string {
	if a, ok := s.pending[f.key]; ok {
		return a
	}
	return f.current(s.was)
}

func (s *settingsRun) rows() []string {
	rows := make([]string, 0, len(settings)+3)
	for _, f := range settings {
		row := f.label + ": " + s.value(f)
		if _, changed := s.pending[f.key]; changed {
			row += "   (changed)"
		}
		rows = append(rows, row)
	}
	coordinator := s.was.Coordinator
	if coordinator == "" {
		coordinator = "(none)"
	}
	return append(rows, rowCoordinator+": "+coordinator+"   (not changed here)", rowSave+" ("+s.waiting()+")", rowDiscard)
}

func (s *settingsRun) run(ctx context.Context) term.ExitCode {
	for {
		at, err := s.w.Prompts.Pick(ctx, s.heading(""), "Settings of team "+s.team+": changes wait here until Save.", s.rows())
		if errors.Is(err, ui.ErrLeave) {
			left, code := s.leave(ctx)
			if code != term.ExitOK || left {
				return code
			}
			continue
		}
		if code, stop := s.w.asked(err); stop {
			return code
		}
		switch {
		case at < len(settings):
			if code, stop := s.edit(ctx, settings[at]); stop {
				return code
			}
		case at == len(settings):
			s.w.say("The coordinator of a team is not changed here: who may change it is an open owner decision. " +
				"Edit coordinator in the host_vars by hand, and name the team in the approval.")
		case at == len(settings)+1:
			if done, code := s.save(ctx); done {
				return code
			}
		default:
			return term.ExitOK
		}
	}
}

// leave is whether the screen is left: at once with nothing waiting, else after asking. A
// question that fails is a failure of the wizard, not a yes.
func (s *settingsRun) leave(ctx context.Context) (bool, term.ExitCode) {
	if len(s.pending) == 0 {
		return true, term.ExitOK
	}
	yes, err := s.w.Prompts.Confirm(ctx, s.heading("Leave"), s.waiting()+". Leave the settings and lose them?", false)
	if code, stop := s.w.asked(err); stop {
		return true, code
	}
	return yes, term.ExitOK
}

// edit asks a field's new value until the declaration accepts it with the other waiting
// answers, maxTries at most; a cancel leaves it as it was.
func (s *settingsRun) edit(ctx context.Context, f setting) (term.ExitCode, bool) {
	original := f.current(s.was)
	value := s.value(f)
	for range maxTries {
		answer, err := s.w.Prompts.Input(ctx, s.heading(f.label), f.about, f.label, value)
		if errors.Is(err, ui.ErrCancelled) {
			s.w.say("%s is as it was.", f.label)
			return term.ExitOK, false
		}
		if code, stop := s.w.asked(err); stop {
			return code, true
		}
		answer = strings.TrimSpace(answer)
		if answer == original {
			delete(s.pending, f.key)
			return term.ExitOK, false
		}
		trial := maps.Clone(s.pending)
		trial[f.key] = answer
		if err := s.w.Writer.Check(s.entryEdit(trial)); err != nil {
			s.w.say("%s was refused: %s", f.label, err.Error())
			value = answer
			continue
		}
		s.pending[f.key] = answer
		return term.ExitOK, false
	}
	s.w.say("Giving up after %d tries; %s is as it was.", maxTries, f.label)
	return term.ExitOK, false
}

// entryEdit is the declaration edit that puts answers into the team's entry, in field order.
func (s *settingsRun) entryEdit(answers map[string]string) func(*declwrite.Doc) error {
	return func(d *declwrite.Doc) error {
		e, ok := d.Team(s.team)
		if !ok {
			return errors.New("team " + s.team + " is no longer declared")
		}
		for _, f := range settings {
			if a, set := answers[f.key]; set {
				f.apply(e, a)
			}
		}
		return nil
	}
}

// save shows what will change and writes it; done is whether the screen ends.
func (s *settingsRun) save(ctx context.Context) (bool, term.ExitCode) {
	if len(s.pending) == 0 {
		s.w.say("Nothing has changed yet.")
		return false, term.ExitOK
	}
	gated := false
	lines := []string{"Written to the host_vars for team " + s.team + ":"}
	for _, f := range settings {
		if a, ok := s.pending[f.key]; ok {
			gated = gated || f.gated
			lines = append(lines, "  "+f.label+": "+f.current(s.was)+" → "+a)
		}
	}
	yes, err := s.w.Prompts.Confirm(ctx, s.heading("Save"), strings.Join(lines, "\n")+"\nWrite these changes?", true)
	if code, stop := s.w.asked(err); stop {
		return true, code
	}
	if !yes {
		s.w.say("Nothing was written.")
		return false, term.ExitOK
	}
	changed, err := s.w.edit(ctx, "edit team "+s.team+"'s settings", s.entryEdit(s.pending))
	if err != nil {
		return true, s.w.refuse("nothing was written: %s", err.Error())
	}
	if !changed {
		s.w.say("Nothing to write: the host_vars already had these values.")
		return true, term.ExitOK
	}
	s.w.next(s.team, gated)
	return true, term.ExitOK
}
