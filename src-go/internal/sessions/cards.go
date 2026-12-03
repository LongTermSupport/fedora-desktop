package sessions

import (
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/hot"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/teamchatlaunch"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// TeamRole is one team a session is a seat of and its role there (coordinator, worker or host),
// "" where the record gives none. The seat number is left out on purpose: a person never needs
// it (Plan 00265 R90).
type TeamRole = hot.TeamRole

// Memberships reads which teams a session is a seat of, and its role in each.
type Memberships interface {
	// Of is the session's teams in its membership's order, none when it has none.
	Of(session string) ([]TeamRole, error)
}

// lookupTeams is the teams of a session from the shared lookup of a running session's
// membership (hot.Lookup, register R51), the one `ccy-teams session list` reads, so the picker
// never shows a session the list does not: a v1 (agent-bus) session's membership directory, a
// teamchat session's desired.json, the newer where both are on disk (R65), and none for a
// session whose launch left the bus out, whatever an earlier launch of its name left. The status
// line inside a teamchat session reads its link's status.json, which lives in the container's
// private /tmp, so the host reads the membership record the link was given.
type lookupTeams struct {
	getenv func(string) string
	lookup hot.Lookup
}

func (s lookupTeams) Of(session string) ([]TeamRole, error) {
	store, err := registry.Locate(s.getenv)
	if err != nil {
		return nil, err
	}
	rec, err := store.Get(session)
	switch {
	case errors.Is(err, registry.ErrNoRecord):
		// A session with no record owns no membership (Fable's M6 review B1).
		return nil, nil
	case err != nil:
		return nil, err
	}
	runtime := s.getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		return nil, errors.New("XDG_RUNTIME_DIR is not an absolute path, so no session's membership can be found; run from your desktop login session")
	}
	kind := membership.KindCcy
	if rec.Prefix == membership.KindCC {
		kind = membership.KindCC
	}
	run, err := s.lookup.Running(runtime, kind, rec)
	if err != nil {
		return nil, err
	}
	return run.Roles(session)
}

// teamchatSeats is ccy-teams' opener of a running teamchat session's seats
// (teamchatlaunch.Verbs.HotSeats over the owner's seat store), which the lookup reads a v2
// session by. The picker only reads them; the take and release parts are wired as ccy-teams
// wires them, so nothing is left nil.
func teamchatSeats(getenv func(string) string, stderr io.Writer) func(checkout, session, kind string) (hot.TeamchatSeats, bool, error) {
	verbs := &teamchatlaunch.Verbs{
		Getenv: getenv, Stderr: stderr,
		Taker: func(cfg seat.Config) teamchatlaunch.Taker {
			return teamchatlaunch.StoreTaker{Open: func() (*seat.Store, error) { return seat.Open(cfg) }}
		},
		Holder: func(cfg seat.Config) (teamchatlaunch.Holder, error) {
			store, err := seat.Open(cfg)
			if err != nil {
				return nil, err
			}
			return store, nil
		},
	}
	return func(checkout, session, kind string) (hot.TeamchatSeats, bool, error) {
		seats, found, err := verbs.HotSeats(checkout, session, hot.MemberType(kind))
		if err != nil || !found {
			return nil, false, err
		}
		return seats, true, nil
	}
}

// noRole is a seat whose record gives no duty.
const noRole = "role not recorded"

// cardIndent leads every line of a card after the session's name.
const cardIndent = "  "

// card is the session as the picker shows it, one fact a line, so ui wraps each line to the
// window rather than fzf cutting a wide row: its name; whether another terminal has it, its CPU
// and its directory; each team it is a seat of, with its role there; then what its
// container is on and was started with.
func (r tableRow) card(home string) string {
	state := "detached"
	if r.elsewhere() {
		state = "open elsewhere"
	}
	lines := []string{
		r.Name,
		cardIndent + state + " · " + labelled("CPU", r.CPU) + " · " + term.AbbrevHome(r.Dir, home),
	}
	switch {
	case r.TeamsErr != "":
		lines = append(lines, cardIndent+"teams cannot be read: "+r.TeamsErr)
	case len(r.Teams) == 0:
		lines = append(lines, cardIndent+"in no team")
	}
	for _, t := range r.Teams {
		role := t.Role
		if role == "" {
			role = noRole
		}
		lines = append(lines, cardIndent+t.Team+": "+role)
	}
	lines = append(lines, cardIndent+labelled("network", r.Network)+" · "+labelled("token", r.Token)+" · "+labelled("SSH key", r.Keys))
	return strings.Join(lines, "\n")
}

// noBreak is the space a wrapped card never breaks at.
const noBreak = " "

// labelled is a label and its value kept on one line when the card wraps.
func labelled(label, value string) string {
	return strings.ReplaceAll(label, " ", noBreak) + noBreak + value
}

// withTeams is the rows with each session's teams read from its membership record; a record
// that cannot be read is said on its card.
func (a *App) withTeams(rows []tableRow) []tableRow {
	for i := range rows {
		teams, err := a.Teams.Of(rows[i].Name)
		if err != nil {
			rows[i].TeamsErr = err.Error()
			continue
		}
		rows[i].Teams = teams
	}
	return rows
}
