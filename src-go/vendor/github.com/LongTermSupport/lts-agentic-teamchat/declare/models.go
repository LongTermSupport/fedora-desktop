package declare

import (
	"maps"
	"slices"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A team's `models` (Plan 00003 Task 2.1): a sparse map of member handle to the model and effort
// that seat declares it runs. It is the single source of what a seat runs: the assignment check
// reads it here, and the launch frame carries it, with the floor of the seat's role, to the
// keeper. Optional: a seat that declares none has no check made against it.

const keyModels = "models"

// SeatModel is the model and effort a seat declares it runs.
type SeatModel struct {
	Model  modelladder.Model
	Effort modelladder.Effort
}

// models reads n as a `models` object: at most maxDuties agent handles, each to a model and an
// effort on the ladders; nil for an empty one. The rule that needs the team's floors is checkModels'.
func (n node) models() (map[string]SeatModel, error) {
	if n.v.Kind() != proto.KindObject {
		return nil, n.fail("is not an object")
	}
	members := n.v.Members()
	if len(members) > maxDuties {
		return nil, n.fail("holds more than " + strconv.Itoa(maxDuties) + " entries")
	}
	var out map[string]SeatModel
	for _, m := range members {
		at := node{path: n.key(m.Key).path, v: m.Val}
		if !validHandle(m.Key) {
			return nil, at.fail(problemNotHandle)
		}
		sm, err := at.seatModel()
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string]SeatModel{}
		}
		out[m.Key] = sm
	}
	return out, nil
}

// seatModel reads n as `{"model": ..., "effort": ...}`, both on their ladders.
func (n node) seatModel() (SeatModel, error) {
	f, err := n.object([]string{keyModel, keyEffort})
	if err != nil {
		return SeatModel{}, err
	}
	text, err := f.at(keyModel).str()
	if err != nil {
		return SeatModel{}, err
	}
	effortText, err := f.at(keyEffort).str()
	if err != nil {
		return SeatModel{}, err
	}
	model, err := modelladder.ParseModel(text)
	if err != nil {
		return SeatModel{}, f.at(keyModel).fail("is not on the model ladder")
	}
	effort, err := modelladder.ParseEffort(effortText)
	if err != nil {
		return SeatModel{}, f.at(keyEffort).fail("is not on the effort ladder")
	}
	return SeatModel{Model: model, Effort: effort}, nil
}

// roleOf is the role handle holds in t: the coordinator, or a worker.
func (t Team) roleOf(handle string) roles.Role {
	return roles.OfDuty(duty.Of(handle, t.Coordinator, t.Duties))
}

// checkModels holds each declared seat to the floor of its role (D2, D17). The refusal names the
// role and its floor and never the model the seat declared.
func checkModels(t Team, f fields) error {
	for _, h := range slices.Sorted(maps.Keys(t.Models)) {
		sm := t.Models[h]
		role := t.roleOf(h)
		floor, has := roles.EffectiveFloor(role, t.Policy.Floors)
		if !has {
			continue
		}
		if err := roles.CheckAssign(role, sm.Model, sm.Effort, t.Policy.Floors); err != nil {
			return f.at(keyModels).key(h).fail("is below the floor of its role: a " + string(role) + " needs at least " +
				floor.Model() + " at " + floor.Effort.String() + " effort")
		}
	}
	return nil
}

// modelsValue is models as a JSON object, keys in order.
func modelsValue(models map[string]SeatModel) proto.Value {
	members := make([]proto.Member, 0, len(models))
	for _, h := range slices.Sorted(maps.Keys(models)) {
		sm := models[h]
		members = append(members, proto.M(h, proto.Obj(
			proto.M(keyModel, proto.Str(sm.Model.String())), proto.M(keyEffort, proto.Str(sm.Effort.String())))))
	}
	return proto.Obj(members...)
}
