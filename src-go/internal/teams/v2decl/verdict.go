// Package v2decl is ccy-teams' work on a v2 team's declaration (teamchat_teams and
// teamchat_lxc_members in the host's host_vars, Plan 00282 Task 2.6): the applied-against-declared
// verdict of `ccy-teams apply`, and the wizards that write the declaration. The play
// (playbooks/imports/play-teamchat.yml) is what applies a declaration; nothing here runs it, and
// nothing here approves a declaration change or changes a coordinator (owner decision D4).
package v2decl

import (
	"errors"
	"fmt"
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
	// NotCompared names the declared settings the record does not hold, which only the play can
	// apply or check.
	NotCompared []string
}

// Current is a team a play run would leave as it is.
func (v Verdict) Current() bool { return len(v.Changes) == 0 }

// notCompared is declared settings the status record carries no copy of.
var notCompared = []string{"port", "server name", "description", "networks", "trust", "colour"}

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
		v.Changes = compare(d, t, rec)
		v.NotCompared = notCompared
	}
	return v, nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func compare(d declare.Declaration, t declare.Team, rec status.Record) []string {
	var out []string
	if rec.Name != t.Name {
		out = append(out, fmt.Sprintf("name: the record has %q, declared %q", rec.Name, t.Name))
	}
	out = append(out, compareHumans(t, rec)...)
	if t.Coordinator != "" && coordinatorOf(rec) != t.Coordinator {
		out = append(out, fmt.Sprintf("coordinator: the record has %q, declared %q", coordinatorOf(rec), t.Coordinator))
	}
	return append(out, compareLXC(d, t, rec)...)
}

func compareHumans(t declare.Team, rec status.Record) []string {
	var out []string
	enrolled := map[string]bool{}
	for _, h := range rec.Humans {
		if h.State == "enrolled" {
			enrolled[h.Name] = true
		}
	}
	for _, name := range t.Humans {
		if !enrolled[name] {
			out = append(out, "add person "+name)
		}
	}
	for _, h := range rec.Humans {
		if h.State == "enrolled" && !slices.Contains(t.Humans, h.Name) {
			out = append(out, "person "+h.Name+" is enrolled but no longer declared")
		}
	}
	return out
}

func compareLXC(d declare.Declaration, t declare.Team, rec status.Record) []string {
	declared := 0
	for _, m := range d.LXC {
		if m.Team == t.ID && m.State == declare.StatePresent {
			declared++
		}
	}
	held := 0
	for _, m := range rec.Members {
		if m.Kind == status.KindLXC && m.State == "enrolled" {
			held++
		}
	}
	if declared != held {
		return []string{fmt.Sprintf("LXC members: %d declared present, %d enrolled in the record", declared, held)}
	}
	return nil
}

func coordinatorOf(rec status.Record) string {
	for _, m := range rec.Members {
		if m.Role == "coordinator" && m.State == "enrolled" {
			return m.Handle
		}
	}
	return ""
}
