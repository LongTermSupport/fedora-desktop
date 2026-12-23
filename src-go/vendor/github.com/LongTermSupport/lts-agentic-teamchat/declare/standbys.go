package declare

import (
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
)

// A team's `standbys` (Plan 00002 Task 1.1): the seat that stands in for the coordinator while it is
// absent. None, or one entry. The entry is held to every rule the coordinator is (a valid agent
// handle, never a host member) and is never the coordinator itself, never the liaison, and only
// declared for a team that declares a coordinator. The field is gated as an ordered value, optional
// in an approval file written before it existed, which then approves none. Which edits are refused
// while a stand-in is acting is the host tick's to decide (Plan 00002 Task 1.5), as only it holds
// that fact.

const keyStandbys = "standbys"

// maxStandbys caps a team's `standbys` entries.
const maxStandbys = 1

const (
	problemStandbyIsCoordinator = "is the team's coordinator, which cannot stand in for itself"
	problemStandbyIsLiaison     = "is the team's liaison, which cannot stand in as coordinator"
	problemStandbyNoCoordinator = "is declared before the team's coordinator, which it stands in for: set coordinator first"
)

// standbyProblem is why handle cannot be the team's standby, "" when it can.
func standbyProblem(coordinator, handle string, duties map[string]duty.Duty) string {
	switch {
	case !validHandle(handle):
		return problemNotHandle
	case coordinator == "":
		return problemStandbyNoCoordinator
	case handle == coordinator:
		return problemStandbyIsCoordinator
	case duties[handle] == duty.Liaison:
		return problemStandbyIsLiaison
	}
	return coordinatorProblem(handle)
}

// standbys reads n as a `standbys` list: at most maxStandbys agent handles; nil for an empty one.
// The rules that need the coordinator are checkStandbys'.
func (n node) standbys() ([]string, error) {
	out, err := n.strings(0, maxStandbys, validHandle, problemNotHandle)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return out, nil
}

// checkStandbys holds a team's standbys to its coordinator and duties.
func checkStandbys(coordinator string, standbys []string, duties map[string]duty.Duty, f fields) error {
	for _, h := range standbys {
		if p := standbyProblem(coordinator, h, duties); p != "" {
			return f.at(keyStandbys).fail(p)
		}
	}
	return nil
}

// standbyAfterCoordinator is the team's standbys once its coordinator is changed to coordinator
// (DESIGN.md section 3): the stand-in becoming the declared coordinator consumes its entry, so the
// declaration needs no second edit; a coordinator changed to any other seat leaves the standby as
// it was; a coordinator removed from a team that still has a standby is refused, as a standby
// needs a coordinator to stand in for.
func standbyAfterCoordinator(standbys []string, coordinator string) ([]string, error) {
	switch {
	case len(standbys) == 0:
		return nil, nil
	case coordinator == "":
		return nil, fmt.Errorf("%s: remove the standby first; a standby needs the coordinator it stands in for", keyCoordinator)
	case standbys[0] == coordinator:
		return nil, nil
	}
	return standbys, nil
}

// changeStandbys adds the standby of a team with none, replaces the one it has, or removes the one
// named, by the rules of a declared entry.
func changeStandbys(cur []string, coordinator string, duties map[string]duty.Duty, ch Change) ([]string, error) {
	if ch.Op != OpAdd && ch.Op != OpRemove && ch.Op != OpSet {
		return nil, badOp(ch.Field, "--add, --remove or --set")
	}
	if ch.Op != OpRemove && standbyProblem(coordinator, ch.Value, duties) != "" {
		return nil, badValue(ch.Field)
	}
	held := slices.Contains(cur, ch.Value)
	switch {
	case ch.Op == OpAdd && len(cur) > 0:
		return nil, fmt.Errorf("%s: the team has a standby already; --set replaces it", ch.Field)
	case ch.Op == OpAdd, ch.Op == OpSet && !held:
		return []string{ch.Value}, nil
	case ch.Op == OpRemove && held:
		return nil, nil
	}
	return nil, noChange(ch.Field)
}
