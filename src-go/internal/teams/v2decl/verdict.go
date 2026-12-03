// Package v2decl is ccy-teams' work on a v2 team's declaration (teamchat_teams and
// teamchat_lxc_members in the host's host_vars, Plan 00282 Task 2.6): the applied-against-declared
// verdict of `ccy-teams apply`, and the wizards that write the declaration. The play
// (playbooks/imports/play-teamchat.yml) is what applies a declaration; nothing here runs it, and
// nothing here approves a declaration change or changes a coordinator (owner decision D4).
package v2decl

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/status"
)

// ErrNotDeclared is a team no teamchat_teams entry names.
var ErrNotDeclared = errors.New("not declared")

// Verdict is a team's declaration read against its status record: what a play run would change.
type Verdict struct {
	Team   string
	Absent bool // the declaration says state: absent
	Built  bool // a status record exists
	// Stale is a record past its expiry: what it says is as of the last health check.
	Stale bool
	// Changes is what a play run would change, one line each; empty when the team is as declared.
	Changes []string
	// Notes are members the record holds in a state other than enrolled (parked, lost): not
	// changes a play run makes, but said so a difference is not read into them.
	Notes []string
	// NotCompared names the declared settings the record does not hold, which only the play can
	// apply or check.
	NotCompared []string
}

// Current is a team a play run would leave as it is.
func (v Verdict) Current() bool { return len(v.Changes) == 0 }

// Settings the status record carries no copy of: only the play applies or checks them.
var notCompared = []string{
	"port", "server name", "description", "url", "networks", "trust", "colour", "connections per source",
	"carried from", "LXC members' container, user, checkout, seat and site (the record holds their handles only)",
}

// Judge reads team id's declaration in d against its status record (found false: none). A team
// the declaration does not name is refused by name: taking one down is remove's.
func Judge(d declare.Declaration, id paths.TeamID, rec status.Record, found bool, now time.Time) (Verdict, error) {
	i := slices.IndexFunc(d.Teams, func(t declare.Team) bool { return t.ID == id })
	if i < 0 {
		return Verdict{}, fmt.Errorf("%w: team %s has no teamchat_teams entry", ErrNotDeclared, id)
	}
	t := d.Teams[i]
	v := Verdict{Team: id.String(), Absent: t.State == declare.StateAbsent, Built: found}
	if found {
		v.Stale = now.UnixMilli() >= rec.ExpiresMS
	}
	switch {
	case v.Absent && found:
		v.Changes = append(v.Changes, "take the team down (purge: "+yesNo(t.Purge)+")")
	case v.Absent:
	case !found:
		v.Changes = append(v.Changes, "build the team: no status record (never applied, or not read yet)")
		v.NotCompared = notCompared
	default:
		v.Changes, v.Notes = compare(d, t, rec)
		v.NotCompared = slices.Clone(notCompared)
		if t.Coordinator == "" {
			v.NotCompared = append(v.NotCompared, "coordinator (none declared, so the record's is not checked)")
		}
	}
	return v, nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func compare(d declare.Declaration, t declare.Team, rec status.Record) (changes, notes []string) {
	if rec.Name != t.Name {
		changes = append(changes, fmt.Sprintf("name: the record has %q, declared %q", rec.Name, t.Name))
	}
	c, n := compareHumans(t, rec)
	changes, notes = append(changes, c...), append(notes, n...)
	c, n = compareCoordinator(t, rec)
	changes, notes = append(changes, c...), append(notes, n...)
	c, n = compareLXC(d, t, rec)
	changes, notes = append(changes, c...), append(notes, n...)
	return append(changes, compareDuties(t, rec)...), notes
}

func compareHumans(t declare.Team, rec status.Record) (changes, notes []string) {
	states := map[string]string{}
	for _, h := range rec.Humans {
		states[h.Name] = h.State
	}
	for _, name := range t.Humans {
		switch state, ok := states[name]; {
		case !ok:
			changes = append(changes, "add person "+name)
		case state != rosterEnrolled:
			notes = append(notes, "person "+name+" is "+state+" in the record")
		}
	}
	for _, h := range rec.Humans {
		if h.State == rosterEnrolled && !slices.Contains(t.Humans, h.Name) {
			changes = append(changes, "person "+h.Name+" is enrolled but no longer declared")
		}
	}
	return changes, notes
}

// rosterEnrolled is the record's state of a member or person that is in the team and neither
// parked, lost nor retired.
const rosterEnrolled = "enrolled"

func compareCoordinator(t declare.Team, rec status.Record) (changes, notes []string) {
	if t.Coordinator == "" {
		return nil, nil
	}
	for _, m := range rec.Members {
		if m.Handle != t.Coordinator {
			continue
		}
		switch {
		case m.State != rosterEnrolled:
			return nil, []string{"coordinator " + m.Handle + " is " + m.State + " in the record"}
		case m.Role != "coordinator":
			return []string{fmt.Sprintf("coordinator: %s is a %s in the record, declared coordinator", m.Handle, m.Role)}, nil
		}
		return nil, nil
	}
	return []string{fmt.Sprintf("coordinator: %q is not a member in the record, declared coordinator", t.Coordinator)}, nil
}

func compareLXC(d declare.Declaration, t declare.Team, rec status.Record) (changes, notes []string) {
	declared := 0
	for _, m := range d.LXC {
		if m.Team == t.ID && m.State == declare.StatePresent {
			declared++
		}
	}
	held := 0
	for _, m := range rec.Members {
		if m.Kind != status.KindLXC || m.State == "retired" {
			continue
		}
		held++
		if m.State != rosterEnrolled {
			notes = append(notes, "LXC member "+m.Handle+" is "+m.State+" in the record")
		}
	}
	if declared != held {
		changes = append(changes, fmt.Sprintf("LXC members: %d declared present, %d in the record (enrolled, parked or lost)", declared, held))
	}
	return changes, notes
}

func compareDuties(t declare.Team, rec status.Record) []string {
	var out []string
	for _, handle := range slices.Sorted(maps.Keys(t.Duties)) {
		for _, m := range rec.Members {
			if m.Handle == handle && m.Duty != nil && *m.Duty != t.Duties[handle] {
				out = append(out, fmt.Sprintf("duty of %s: the record has %s, declared %s", handle, *m.Duty, t.Duties[handle]))
			}
		}
	}
	return out
}
