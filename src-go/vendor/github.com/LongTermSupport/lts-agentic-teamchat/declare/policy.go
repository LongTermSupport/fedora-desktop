package declare

import (
	"maps"
	"slices"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A team's `policy` (Plan 00003 Task 1.3): the model floor of each role it sets, how many
// deployers it allows, who may authorise a deploy, and the optional allowances. Everything is
// optional, so a team that declares none sees no change, and the rules a value must meet are
// checked here at decode, never later. The field is gated with the security fields: a policy
// that widens who may talk or deploy is the owner's to approve.

const (
	keyPolicy      = "policy"
	keyFloors      = "floors"
	keyDeployers   = "deployers"
	keyAuthorisers = "authorisers"
	keyAllow       = "allow"
	keyModel       = "model"
	keyEffort      = "effort"
)

// maxDeployers is the most deployers a team may allow (D5).
const maxDeployers = 4

// allowances are the optional channels a team may open, all off by default (D10); none can name the
// deployer. In order.
var allowances = []string{"collaborators_with_humans", "collaborators_with_workers", "reviewers_talk", "workers_talk"}

// Policy is a team's declared policy. A zero value declares nothing.
type Policy struct {
	// Floors are the model floors the team sets, by role; a role not named has the contract's.
	Floors map[roles.Role]modelladder.Floor
	// Deployers is how many deployers the team allows, 0 for none (D5).
	Deployers int
	// Authorisers are the humans who may authorise a deploy, sorted; required when Deployers is above 0
	// (D8).
	Authorisers []string
	// Allow are the allowances the team opens, sorted.
	Allow []string
}

// IsZero is whether the policy declares nothing.
func (p Policy) IsZero() bool {
	return len(p.Floors) == 0 && p.Deployers == 0 && len(p.Authorisers) == 0 && len(p.Allow) == 0
}

func (p Policy) clone() Policy {
	p.Floors = maps.Clone(p.Floors)
	p.Authorisers = slices.Clone(p.Authorisers)
	p.Allow = slices.Clone(p.Allow)
	return p
}

// policy reads n as a `policy` object of a team whose humans are humans: every authoriser is one of
// them. It returns the zero policy for an empty object.
func (n node) policy(humans []string) (Policy, error) {
	f, err := n.object(nil, keyFloors, keyDeployers, keyAuthorisers, keyAllow)
	if err != nil {
		return Policy{}, err
	}
	var p Policy
	if f.has(keyFloors) {
		if p.Floors, err = f.at(keyFloors).floors(); err != nil {
			return Policy{}, err
		}
	}
	if f.has(keyDeployers) {
		if p.Deployers, err = deployerCount(f.at(keyDeployers)); err != nil {
			return Policy{}, err
		}
	}
	switch {
	case f.has(keyAuthorisers) && p.Deployers == 0:
		return Policy{}, f.at(keyAuthorisers).fail("is allowed only when deployers is above 0")
	case !f.has(keyAuthorisers) && p.Deployers > 0:
		return Policy{}, f.at(keyAuthorisers).fail("is required when deployers is above 0")
	case f.has(keyAuthorisers):
		isHuman := func(s string) bool { return slices.Contains(humans, s) }
		if p.Authorisers, err = f.at(keyAuthorisers).strings(1, maxHumans, isHuman, "is not one of the team's humans"); err != nil {
			return Policy{}, err
		}
		slices.Sort(p.Authorisers)
	}
	if f.has(keyAllow) {
		if p.Allow, err = f.at(keyAllow).strings(0, len(allowances), isAllowance, "is not an allowance"); err != nil {
			return Policy{}, err
		}
		slices.Sort(p.Allow)
		if len(p.Allow) == 0 {
			p.Allow = nil
		}
	}
	return p, nil
}

func isAllowance(s string) bool { return slices.Contains(allowances, s) }

func deployerCount(n node) (int, error) {
	v, err := n.integer()
	if err != nil {
		return 0, err
	}
	if v < 0 || v > maxDeployers {
		return 0, n.fail("is not 0 to " + strconv.Itoa(maxDeployers))
	}
	return int(v), nil
}

// floors reads n as an object of role to floor, each at or above its role's absolute floor (D3).
func (n node) floors() (map[roles.Role]modelladder.Floor, error) {
	if n.v.Kind() != proto.KindObject {
		return nil, n.fail("is not an object")
	}
	var out map[roles.Role]modelladder.Floor
	for _, m := range n.v.Members() {
		at := node{path: n.key(m.Key).path, v: m.Val}
		role, ok := roles.Parse(m.Key)
		if !ok {
			return nil, at.fail("is not a role")
		}
		floor, err := at.floor(role)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[roles.Role]modelladder.Floor{}
		}
		out[role] = floor
	}
	return out, nil
}

// floor reads n as a floor of role: a model and an effort, on the ladder, not below what the role's
// contract allows.
func (n node) floor(role roles.Role) (modelladder.Floor, error) {
	f, err := n.object([]string{keyModel, keyEffort})
	if err != nil {
		return modelladder.Floor{}, err
	}
	model, err := f.at(keyModel).str()
	if err != nil {
		return modelladder.Floor{}, err
	}
	effortText, err := f.at(keyEffort).str()
	if err != nil {
		return modelladder.Floor{}, err
	}
	effort, err := modelladder.ParseEffort(effortText)
	if err != nil {
		return modelladder.Floor{}, f.at(keyEffort).fail("is not on the effort ladder")
	}
	floor, err := modelladder.ParseFloor(model, effort)
	if err != nil {
		return modelladder.Floor{}, f.at(keyModel).fail("is not on the model ladder")
	}
	if c, ok := roles.ContractOf(role); ok {
		if least, has := c.AbsoluteFloor(); has && !floor.AtLeast(least) {
			return modelladder.Floor{}, n.fail("is below the least a " + string(role) + " may run")
		}
	}
	return floor, nil
}

// value is the policy as a JSON object, keys in order; a field with nothing declared is left out.
func (p Policy) value() proto.Value {
	var members []proto.Member
	if len(p.Floors) > 0 {
		floors := make([]proto.Member, 0, len(p.Floors))
		for _, r := range slices.Sorted(maps.Keys(p.Floors)) {
			fl := p.Floors[r]
			floors = append(floors, proto.M(string(r), proto.Obj(
				proto.M(keyModel, proto.Str(fl.Model())), proto.M(keyEffort, proto.Str(fl.Effort.String())))))
		}
		members = append(members, proto.M(keyFloors, proto.Obj(floors...)))
	}
	if p.Deployers > 0 {
		members = append(members, proto.M(keyDeployers, proto.Int(int64(p.Deployers))))
	}
	if len(p.Authorisers) > 0 {
		members = append(members, proto.M(keyAuthorisers, strArray(p.Authorisers)))
	}
	if len(p.Allow) > 0 {
		members = append(members, proto.M(keyAllow, strArray(p.Allow)))
	}
	return proto.Obj(members...)
}

// text is the policy as the gate prints it: compact JSON, `-` for none.
func (p Policy) text() string {
	if p.IsZero() {
		return none
	}
	return string(p.value().Compact())
}

// changePolicy sets the policy to the JSON object given, by the rules of a declared one.
func changePolicy(cur Policy, humans []string, ch Change) (Policy, error) {
	if ch.Op != OpSet {
		return Policy{}, badOp(ch.Field, "--set")
	}
	v, err := proto.Parse([]byte(ch.Value))
	if err != nil {
		return Policy{}, badValue(ch.Field)
	}
	p, err := node{path: keyPolicy, v: v}.policy(humans)
	if err != nil {
		return Policy{}, err
	}
	if p.text() == cur.text() {
		return Policy{}, noChange(ch.Field)
	}
	return p, nil
}
