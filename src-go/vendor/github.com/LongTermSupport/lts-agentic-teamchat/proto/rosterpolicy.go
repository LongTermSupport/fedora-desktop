package proto

import (
	"maps"
	"slices"
)

// The roles Plan 00003 adds, decoded here before any writer exists (Task 4.2).
const (
	RoleReviewer     = "reviewer"
	RoleCollaborator = "collaborator"
	RoleDeployer     = "deployer"
	// RoleSuspended is a seat demoted for a model below its role's floor: it keeps its place in the
	// roster and holds no privilege.
	RoleSuspended = "suspended"
)

// Policy is the roster's optional `policy` key. The zero value is a team with no policy, written as
// no key at all.
type Policy struct {
	Floors      map[string]PolicyFloor
	Deployers   int
	Authorisers []string
	Allow       []string
}

// PolicyFloor is the model floor of one role, by the names the declaration uses.
type PolicyFloor struct {
	Model, Effort string
}

// IsZero is whether the policy declares nothing.
func (p Policy) IsZero() bool {
	return len(p.Floors) == 0 && p.Deployers == 0 && len(p.Authorisers) == 0 && len(p.Allow) == 0
}

// MaxDeployers bounds the deployers a policy allows.
const MaxDeployers = 4

const rulePolicy = "policy"

// policyAllowances are the channels a policy may open, in the order they are written.
var policyAllowances = []string{"collaborators_with_humans", "collaborators_with_workers", "reviewers_talk", "workers_talk"}

// policyRoles are the roles a floor may name.
var policyRoles = []string{RoleCoordinator, RoleWorker, RoleProbe, RoleLiaison, RoleReviewer, RoleCollaborator, RoleDeployer}

// decodePolicy is the `policy` key: an object whose every key is optional. Its shape is read here;
// what a value may be is Validate's.
func decodePolicy(f *fields) Policy {
	obj, ok := f.object("policy", true, rulePolicy)
	if !ok {
		return Policy{}
	}
	pf := readFields(obj, rulePolicy)
	p := Policy{
		Deployers:   int(pf.integer("deployers", false, 0, rulePolicy)),
		Authorisers: pf.strs("authorisers", false, rulePolicy),
		Allow:       pf.strs("allow", false, rulePolicy),
	}
	if floors, ok := pf.object("floors", false, rulePolicy); ok {
		p.Floors = decodeFloors(pf, floors)
	}
	f.fail(pf.rule)
	return p
}

func decodeFloors(pf *fields, obj Value) map[string]PolicyFloor {
	floors := make(map[string]PolicyFloor, len(obj.members))
	for _, m := range obj.members {
		ff := readFields(m.Val, rulePolicy)
		floors[m.Key] = PolicyFloor{Model: ff.str("model", true, rulePolicy), Effort: ff.str("effort", true, rulePolicy)}
		pf.fail(ff.rule)
	}
	return floors
}

// validPolicy: deployers 0 to MaxDeployers; authorisers exactly when deployers is above 0, distinct
// and each a human of the team; allowances known and distinct; each floor on a known role with a
// model and an effort named.
func (r Roster) validPolicy() bool {
	p := r.Policy
	if p.Deployers < 0 || p.Deployers > MaxDeployers || (p.Deployers > 0) != (len(p.Authorisers) > 0) {
		return false
	}
	if len(p.Authorisers) > 0 && !distinctList(p.Authorisers, 1, maxHumans, r.IsHuman) {
		return false
	}
	if len(p.Allow) > 0 && !distinctList(p.Allow, 1, len(policyAllowances), func(s string) bool { return slices.Contains(policyAllowances, s) }) {
		return false
	}
	for role, fl := range p.Floors {
		if !slices.Contains(policyRoles, role) || fl.Model == "" || fl.Effort == "" {
			return false
		}
	}
	return true
}

// Encode is the policy key's object, every field only when set.
func (p Policy) Encode() Value {
	var out []Member
	if len(p.Floors) > 0 {
		floors := make([]Member, 0, len(p.Floors))
		for _, role := range slices.Sorted(maps.Keys(p.Floors)) {
			fl := p.Floors[role]
			floors = append(floors, M(role, Obj(M("model", Str(fl.Model)), M("effort", Str(fl.Effort)))))
		}
		out = append(out, M("floors", Obj(floors...)))
	}
	if p.Deployers > 0 {
		out = append(out, M("deployers", Int(int64(p.Deployers))))
	}
	if len(p.Authorisers) > 0 {
		out = append(out, M("authorisers", strArray(p.Authorisers)))
	}
	if len(p.Allow) > 0 {
		out = append(out, M("allow", strArray(p.Allow)))
	}
	return Obj(out...)
}
