// Package roles holds the closed set of a team's roles and each role's contract as data (Plan
// 00003). A role is named here once: proto's roster values and the declaration's duties are
// checked against this set by this package's tests, so none can drift from it.
//
// Only the coordinator, the worker and the liaison are on the wire today; the reviewer, the outside collaborator
// and the deployer follow the upgrade-first rule of the plan, every decoder learning them before any
// writer writes one.
package roles

import (
	"errors"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
)

// Role is a team role, spelt as the roster spells it.
type Role string

// The roles.
const (
	Coordinator  Role = "coordinator"
	Worker       Role = "worker"
	Reviewer     Role = "reviewer"
	Collaborator Role = "collaborator"
	Deployer     Role = "deployer"
	Liaison      Role = "liaison"
)

// All is every role, in the order a table lists them.
var All = []Role{Coordinator, Worker, Reviewer, Collaborator, Deployer, Liaison}

// Contract is what a role is: whether the roster carries it yet, whether it needs a host
// session (D6), and its model floors (D3, D4). A zero floor is none.
type Contract struct {
	Role      Role
	OnWire    bool
	NeedsHost bool
	// VerdictSender is whether a verdict of a seat of this role is accepted: the roster classes it as
	// a coordinator or a worker. HoldsFloor is whether a seat of this role holds a model floor, so is
	// judged and told of a verdict below it. Each role chooses both (Plan 00003 Task 3.7).
	VerdictSender, HoldsFloor bool
	// Default and Absolute are the floor a team gets when it declares none, and the floor no team
	// may go below.
	Default, Absolute modelladder.Floor
}

// DefaultFloor is the floor a team gets for the role when it declares none, if the role has one.
func (c Contract) DefaultFloor() (modelladder.Floor, bool) {
	return c.Default, c.Default.Family != 0
}

// AbsoluteFloor is the floor no team may declare below, if the role has one.
func (c Contract) AbsoluteFloor() (modelladder.Floor, bool) {
	return c.Absolute, c.Absolute.Family != 0
}

// contracts is the contract of every role. The deployer's default is opus 5.5 at medium and its
// absolute floor is sonnet at medium: the smallest family never deploys (D3). No other role has a
// floor at rollout, so no existing coordinator is demoted by an upgrade (D4).
var contracts = []Contract{
	{Role: Coordinator, OnWire: true, VerdictSender: true},
	{Role: Worker, OnWire: true, VerdictSender: true, HoldsFloor: true},
	{Role: Liaison, OnWire: true},
	{Role: Reviewer, HoldsFloor: true},
	{Role: Collaborator, HoldsFloor: true},
	{
		Role:       Deployer,
		NeedsHost:  true,
		HoldsFloor: true,
		Default:    modelladder.Floor{Family: modelladder.Opus, Versioned: true, Major: 5, Minor: 5, Effort: modelladder.Medium},
		Absolute:   modelladder.Floor{Family: modelladder.Sonnet, Effort: modelladder.Medium},
	},
}

// ContractOf is the contract of r, and whether r is a role.
func ContractOf(r Role) (Contract, bool) {
	for _, c := range contracts {
		if c.Role == r {
			return c, true
		}
	}
	return Contract{}, false
}

// EffectiveFloor is the floor in force for role: the team's declared one, else the contract's
// default, and whether there is one. An unknown role has none.
func EffectiveFloor(role Role, declared map[Role]modelladder.Floor) (modelladder.Floor, bool) {
	if f, ok := declared[role]; ok {
		return f, true
	}
	c, ok := ContractOf(role)
	if !ok {
		return modelladder.Floor{}, false
	}
	return c.DefaultFloor()
}

// The refusals of CheckAssign.
var (
	// ErrNotARole is a role the closed set does not hold.
	ErrNotARole = errors.New("not a role")
	// ErrBelowFloor is a seat whose model or effort is below its role's floor.
	ErrBelowFloor = errors.New("below the role's floor")
)

// CheckAssign is whether a seat running model at effort may hold role under the team's declared
// floors (Plan 00003 D2, D17): nil when the role has no floor or the seat meets it, else an error
// naming the role and its floor. An effort not reported fails a floor.
func CheckAssign(role Role, model modelladder.Model, effort modelladder.Effort, declared map[Role]modelladder.Floor) error {
	if _, ok := ContractOf(role); !ok {
		return fmt.Errorf("%w: %q", ErrNotARole, string(role))
	}
	floor, has := EffectiveFloor(role, declared)
	if !has || modelladder.Meets(model, effort, floor) {
		return nil
	}
	return fmt.Errorf("%w: a %s needs at least %s at %s effort, and this seat runs %s at %s",
		ErrBelowFloor, role, floor.Model(), floor.Effort, model.String(), effort)
}

// Parse is the role s names, exactly spelt.
func Parse(s string) (Role, bool) {
	for _, r := range All {
		if string(r) == s {
			return r, true
		}
	}
	return "", false
}

// OfDuty is the role a seat of duty d has on the wire: the coordinator duty is the coordinator role,
// the liaison duty is the liaison role, and the worker, host and standby duties are workers (a host
// seat is a worker unless it is declared a deployer, and a standby is one until the host tick
// makes it the coordinator).
func OfDuty(d duty.Duty) Role {
	switch d {
	case duty.Coordinator:
		return Coordinator
	case duty.Liaison:
		return Liaison
	case duty.Worker, duty.Host, duty.Standby:
		return Worker
	}
	return Worker
}

// ForDuty is the wire role of a seat: the coordinator's if the roster makes it the coordinator, the
// liaison's if its duty is the liaison, else a worker. A seat whose duty is the coordinator's but
// that the roster does not yet make one is a worker until it is promoted, so a change of
// coordinator never writes two. Every site that writes or reports a seat's role asks here.
func ForDuty(coordinator bool, d duty.Duty) string {
	switch {
	case coordinator:
		return string(Coordinator)
	case d == duty.Liaison:
		return string(Liaison)
	}
	return string(Worker)
}

// ForSeat is the wire role of a seat that is the team's coordinator or is not.
func ForSeat(coordinator bool) string {
	if coordinator {
		return string(Coordinator)
	}
	return string(Worker)
}

// IsCoordinator is whether the wire role is the coordinator's.
func IsCoordinator(role string) bool { return role == string(Coordinator) }

// IsLiaison is whether the wire role is the liaison's.
func IsLiaison(role string) bool { return role == string(Liaison) }

// IsWorker is whether the wire role is the worker's, and no other: a role that is neither the
// coordinator nor a worker is not one.
func IsWorker(role string) bool { return role == string(Worker) }
