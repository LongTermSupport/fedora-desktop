package sessions

import (
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// TeamSeat is one team a session is a seat of: the team, the seat it holds there and its role
// (the seat's duty: coordinator, worker or host), "" where the record gives none.
type TeamSeat struct {
	Team, Seat, Role string
}

// Memberships reads which teams a session is a seat of, and its role in each.
type Memberships interface {
	// Of is the session's teams in its record's order, none when it has no record.
	Of(session string) ([]TeamSeat, error)
}

// seatStoreTeams is the teams of a session from its teamchat membership record, the
// desired.json its launch wrote in the owner's seat store (ccy-teams session list reads the
// same). The status line inside the session reads its link's status.json, which lives in the
// container's private /tmp, so the host reads the record the link was given.
type seatStoreTeams struct {
	getenv func(string) string
}

func (s seatStoreTeams) Of(session string) ([]TeamSeat, error) {
	d, found, err := conversation.DesiredOf(session, s.getenv)
	if err != nil || !found {
		return nil, err
	}
	out := make([]TeamSeat, 0, len(d.Seats))
	for _, seat := range d.Seats {
		out = append(out, TeamSeat{Team: seat.Team.String(), Seat: seat.Seat, Role: string(seat.Duty)})
	}
	return out, nil
}

// noRole is a seat whose record gives no duty.
const noRole = "role not recorded"

// cardIndent leads every line of a card after the session's name.
const cardIndent = "  "

// card is the session as the picker shows it, one fact a line, so ui wraps each line to the
// window rather than fzf cutting a wide row: its name; whether another terminal has it, its CPU
// and its directory; each team it is a seat of, with the seat and the role; then what its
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
		lines = append(lines, cardIndent+t.Team+": "+labelled("seat", t.Seat)+" ("+role+")")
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
