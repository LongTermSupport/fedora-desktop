// Package seatdecl is the one judge of whether a teamchat session record's --teams seats are
// ones its checkout declares, of the record's kind (Plan 00266 Task B.2). `ccy-sessions restore`
// refuses a record it judges, and `ccy-teams seats sweep` frees that record's stranded seat, so
// the two never disagree on which records can come back.
package seatdecl

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seat"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/discover"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/sessionname"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
)

const (
	// WhyNotDeclared is a seat this checkout's pool does not have.
	WhyNotDeclared = "seat-not-declared"
	// WhyWrongKind is a seat of the other launcher's kind.
	WhyWrongKind = "seat-wrong-kind"
)

// Check judges records against the pool under the state home Getenv names.
type Check struct {
	Getenv func(string) string
	// Status reads a teamchat team's status record (system.StatusRecord in production); a team
	// with no pool seat here is teamchat's only when it has one.
	Status func(paths.TeamID) (status.Record, bool, error)
}

// Refusal is why rec's --teams seats are not ones a restore starts it on, and the sentence that
// says so; both "" when they are, or when rec is not judged here. Each seat must be one of its
// checkout's pool seats of the team, of the record's kind (podman for ccy, host for cc:
// seatchoice.KindOf of its handle); a team named alone must have a pool seat of that kind. A team
// with no seat in the pool and no status record is an agent-bus team, not judged. What cannot be
// read (a pool seat name that is no seat handle included) is an error, never a verdict.
func (c Check) Refusal(rec registry.Record) (string, string, error) {
	list := discover.RecordTeams(rec)
	kind := map[string]string{membership.KindCcy: seatchoice.KindPodman, membership.KindCC: seatchoice.KindHost}[rec.Prefix]
	if list == "" || kind == "" || !discover.LaunchedWithBus(rec) {
		return "", "", nil
	}
	unjudged := func(err error) error { return fmt.Errorf("its seats %s could not be judged: %w", list, err) }
	pool, err := c.pool(rec)
	if err != nil {
		return "", "", unjudged(err)
	}
	for item := range strings.SplitSeq(list, ",") {
		seat, team, named := strings.Cut(strings.TrimSpace(item), "@")
		if !named {
			seat, team = "", seat
		}
		why, sentence, err := c.seat(pool, seat, team, kind)
		if err != nil {
			return "", "", unjudged(err)
		}
		if why != "" {
			return why, sentence, nil
		}
	}
	return "", "", nil
}

// Renamed is whether earlier is an earlier name of later for seat seatNo of team (Plan 00266 Task
// B.5): both records are of the same launcher, in the same checkout (each path resolved), both
// name the seat (seat@team, or the team alone for later), and earlier's name predates the seat
// naming of ccy 3.124.55 (sessionname.Predates), the rename that made one for every session. Two
// sessions both named as launches are named today are two copies, never a rename: a restorable or
// starting session keeps its seat against the second. A checkout that cannot be resolved is an
// error.
func Renamed(later, earlier registry.Record, seatNo, team string) (bool, error) {
	if later.Prefix != earlier.Prefix || !namesSeat(later, seatNo, team) || !namesSeat(earlier, seatNo, team) ||
		!sessionname.Predates(earlier.Prefix, earlier.Name, discover.RecordTeams(earlier)) {
		return false, nil
	}
	a, err := resolvedCheckout(later)
	if err != nil {
		return false, err
	}
	b, err := resolvedCheckout(earlier)
	if err != nil {
		return false, err
	}
	return a == b, nil
}

// SeatRenamed is Renamed for the pool seat s: its handle's seat number, of its team.
func SeatRenamed(later, earlier registry.Record, s seat.Seat) (bool, error) {
	h, ok := proto.ParseHandle(s.Name.String())
	if !ok {
		return false, fmt.Errorf("seat %s is not a seat handle", s.Name)
	}
	return Renamed(later, earlier, h.Seat, s.Team.String())
}

// namesSeat is whether rec's --teams names seatNo@team, or team alone.
func namesSeat(rec registry.Record, seatNo, team string) bool {
	for item := range strings.SplitSeq(discover.RecordTeams(rec), ",") {
		item = strings.TrimSpace(item)
		if item == team || item == seatNo+"@"+team {
			return true
		}
	}
	return false
}

// resolvedCheckout is rec's checkout with every link in its path resolved.
func resolvedCheckout(rec registry.Record) (string, error) {
	checkout, err := conversation.CheckoutOf(rec)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(checkout)
}

// pool is the pool seats of rec's checkout: the team's seats by team.
func (c Check) pool(rec registry.Record) (func(paths.TeamID) ([]paths.SeatName, error), error) {
	resolved, err := resolvedCheckout(rec)
	if err != nil {
		return nil, err
	}
	key, err := paths.CheckoutKeyOf(resolved)
	if err != nil {
		return nil, err
	}
	state, err := paths.StateHome(c.Getenv("HOME"), c.Getenv("XDG_STATE_HOME"))
	if err != nil {
		return nil, fmt.Errorf("the state home: %w", err)
	}
	store, err := paths.SeatStore(state)
	if err != nil {
		return nil, fmt.Errorf("the seat store: %w", err)
	}
	return func(team paths.TeamID) ([]paths.SeatName, error) { return system.PoolSeats(store, key, team) }, nil
}

// teamchatTeam is team as a teamchat team id; false for a name only an agent-bus team can have.
func teamchatTeam(team string) (paths.TeamID, bool) {
	id, err := paths.ParseTeamID(team)
	return id, err == nil
}

// seat judges one item of a record's --teams: seat@team, or team alone (seat "").
func (c Check) seat(pool func(paths.TeamID) ([]paths.SeatName, error), seat, team, kind string) (string, string, error) {
	id, ok := teamchatTeam(team)
	if !ok {
		return "", "", nil
	}
	seats, err := pool(id)
	if err != nil {
		return "", "", err
	}
	if len(seats) == 0 {
		_, found, err := c.Status(id)
		if err != nil || !found {
			return "", "", err
		}
		return WhyNotDeclared, "this checkout has no seat of team " + team + "; add one with " + seatchoice.AddCommand(team, kind), nil
	}
	var parts []string
	other := ""
	for _, n := range seats {
		h, ok := proto.ParseHandle(n.String())
		if !ok {
			return "", "", fmt.Errorf("pool seat %s of team %s is not a seat handle", n, team)
		}
		parts = append(parts, h.Seat)
		switch {
		case (seat == "" || h.Seat == seat) && h.Type == kind:
			return "", "", nil
		case h.Seat == seat:
			other = n.String()
		}
	}
	ref := team
	if seat != "" {
		ref = seat + "@" + team
	}
	switch {
	case other != "":
		return WhyWrongKind, "its seat " + seatchoice.WrongKind(seat, team, other, kind), nil
	case seat == "":
		return WhyWrongKind, "this checkout has no " + kind + " seat of team " + team + " for a " + seatchoice.Launcher(kind) +
			" launch; add one with " + seatchoice.AddCommand(team, kind), nil
	}
	return WhyNotDeclared, "its seat " + ref + " is not one of this checkout's seats of team " + team + " (it has: " +
		strings.Join(parts, ", ") + "); add one with " + seatchoice.AddCommand(team, kind) + ", or declare the session again", nil
}
