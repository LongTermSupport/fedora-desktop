package system

import (
	"errors"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
)

// ErrTeamGone is a team whose pool seats cannot log in from this machine because the team is
// not installed here: removed (declared absent), or declared but never installed (register R59).
var ErrTeamGone = errors.New("the team's pool seats cannot be taken")

// Declared is what this machine's host_vars say of a teamchat team (teamchat_teams).
type Declared int

// The four answers: no entry for the team, an entry with state present, one with state absent,
// and one present with served_by (served on another machine, Plan 00269 D2).
const (
	NotDeclared Declared = iota
	DeclaredPresent
	DeclaredAbsent
	DeclaredServed
)

// Entry is a team's host_vars entry as Life reads it: what it declares, and with DeclaredServed
// the route to the machine serving it (served_by, an entry of the owner's ssh configuration).
type Entry struct {
	Declared Declared
	Route    string
}

// Where is where a team whose seats can be taken is served: here (a status record), over a
// declared Route, or neither (no record and no entry: undeclared, register R59's fourth case).
type Where struct {
	Here  bool
	Route string
}

// Life is a team's lifecycle on this machine, as every chooser of a pool seat judges it before
// it calls a seat free or takes a named one (register R59): the pool folder outlives the team,
// since `team remove --purge` deletes the team's status record and every server file but never
// the owners' seat stores.
//
//   - A status record: the team is installed here; its seats can be taken.
//   - No record, and the host_vars declare the team absent: it was removed; refused.
//   - No record, and the host_vars declare it present: it is not installed here; refused.
//   - No record, and the host_vars declare it served_by a route: it is served on another
//     machine reached over that route (Plan 00269 D2); its seats can be taken.
//   - No record and no entry: the team is served on another machine (a member placed with
//     `seat place-issued`, docs/agent-bus-cross-network.md); its seats can be taken, and a dead
//     one is found only at its login, since nothing here records another machine's teams.
//
// A source that cannot be read is an error, never a team whose seats can be taken.
type Life struct {
	Status   func(paths.TeamID) (status.Record, bool, error)
	Declared func(paths.TeamID) (Entry, error)
	// HostVars is the file Declared reads, named in a refusal.
	HostVars string
}

// Check is nil for a team whose pool seats can be taken here; ErrTeamGone names why not and
// the way on.
func (l Life) Check(team paths.TeamID) error {
	_, err := l.Where(team)
	return err
}

// Where is where a team whose pool seats can be taken is served; for one whose seats cannot be,
// ErrTeamGone as Check gives it.
func (l Life) Where(team paths.TeamID) (Where, error) {
	if l.Status == nil || l.Declared == nil {
		return Where{}, fmt.Errorf("whether team %s is still installed cannot be judged: no status record or host_vars reader is wired", team)
	}
	_, found, err := l.Status(team)
	if err != nil {
		return Where{}, fmt.Errorf("the status record of team %s (%s): %w", team, paths.StatusFile(team), err)
	}
	if found {
		return Where{Here: true}, nil
	}
	declared, err := l.Declared(team)
	if err != nil {
		return Where{}, fmt.Errorf("whether %s declares team %s: %w", l.HostVars, team, err)
	}
	switch declared.Declared {
	case DeclaredAbsent:
		return Where{}, fmt.Errorf("%w: team %s was removed from this machine (teamchat_teams in %s declares it absent, and it has no status record at %s), "+
			"so its seats in this checkout's pool cannot log in. Use a seat of a live team; a seat of it a session still holds is released with "+
			"ccy-teams seats abandon %s --reason \"<text>\"", ErrTeamGone, team, l.HostVars, paths.StatusFile(team), team)
	case DeclaredPresent:
		return Where{}, fmt.Errorf("%w: team %s is declared in %s but is not installed on this machine (no status record at %s), "+
			"so its seats cannot log in. Run the teamchat play (playbooks/imports/play-teamchat.yml) to install it", ErrTeamGone, team, l.HostVars, paths.StatusFile(team))
	case DeclaredServed:
		return Where{Route: declared.Route}, nil
	case NotDeclared:
	}
	return Where{}, nil
}
