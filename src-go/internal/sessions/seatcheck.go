package sessions

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/conversation"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/discover"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatchoice"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/system"
)

// seatsRefusal is why a teamchat record's --teams seats are not ones a restore starts it on (Plan
// 00266 Task B.2): each seat must be one of its checkout's pool seats of the team, of the record's
// kind (podman for ccy, host for cc: seatchoice.KindOf of its handle); a team named alone must
// have a pool seat of that kind. A team with no seat in the pool and no status record is an
// agent-bus team, not judged here. What cannot be read is a refusal too: a restore starts nothing
// it has not judged.
func (a *App) seatsRefusal(rec registry.Record, file string) restorePlan {
	list := discover.RecordTeams(rec)
	kind := map[string]string{prefixCcy: seatchoice.KindPodman, prefixCC: seatchoice.KindHost}[rec.Prefix]
	if list == "" || kind == "" || !discover.LaunchedWithBus(rec) {
		return restorePlan{}
	}
	pool, err := a.recordPool(rec)
	if err != nil {
		return restorePlan{why: whySeatNotDeclared, sentence: "its seats " + list + " could not be judged: " + err.Error() + keptAt(file)}
	}
	for item := range strings.SplitSeq(list, ",") {
		seat, team, named := strings.Cut(strings.TrimSpace(item), "@")
		if !named {
			seat, team = "", seat
		}
		why, sentence, err := a.seatRefusal(pool, seat, team, kind)
		if err != nil {
			return restorePlan{why: whySeatNotDeclared, sentence: "its seats " + list + " could not be judged: " + err.Error() + keptAt(file)}
		}
		if why != "" {
			return restorePlan{why: why, sentence: sentence + keptAt(file)}
		}
	}
	return restorePlan{}
}

// recordPool is the pool seats of rec's checkout: the team's seats by team.
func (a *App) recordPool(rec registry.Record) (func(paths.TeamID) ([]paths.SeatName, error), error) {
	checkout, err := conversation.CheckoutOf(rec)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		return nil, err
	}
	key, err := paths.CheckoutKeyOf(resolved)
	if err != nil {
		return nil, err
	}
	state, err := paths.StateHome(a.Getenv("HOME"), a.Getenv("XDG_STATE_HOME"))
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

// seatRefusal judges one item of a record's --teams: seat@team, or team alone (seat "").
func (a *App) seatRefusal(pool func(paths.TeamID) ([]paths.SeatName, error), seat, team, kind string) (string, string, error) {
	id, ok := teamchatTeam(team)
	if !ok {
		return "", "", nil
	}
	seats, err := pool(id)
	if err != nil {
		return "", "", err
	}
	if len(seats) == 0 {
		_, found, err := a.TeamStatus(id)
		if err != nil || !found {
			return "", "", err
		}
		return whySeatNotDeclared, "this checkout has no seat of team " + team + "; add one with " + seatchoice.AddCommand(team, kind), nil
	}
	var parts []string
	other := ""
	for _, n := range seats {
		h, ok := proto.ParseHandle(n.String())
		if !ok {
			continue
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
		return whySeatWrongKind, "its seat " + seatchoice.WrongKind(seat, team, other, kind), nil
	case seat == "":
		return whySeatWrongKind, "this checkout has no " + kind + " seat of team " + team + " for a " + seatchoice.Launcher(kind) +
			" launch; add one with " + seatchoice.AddCommand(team, kind), nil
	}
	return whySeatNotDeclared, "its seat " + ref + " is not one of this checkout's seats of team " + team + " (it has: " +
		strings.Join(parts, ", ") + "); add one with " + seatchoice.AddCommand(team, kind) + ", or declare the session again", nil
}
