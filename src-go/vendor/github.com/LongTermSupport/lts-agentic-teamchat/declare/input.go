package declare

import (
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// teamFileVersion is the `v` of `team.json` and of `approved.json`. Version 2 holds `networks` where
// version 1 held `listen` and `allow_from`; v2 of the bus is not deployed, so nothing migrates and a
// version 1 file is refused.
const teamFileVersion = 2

// Input is one present team's declaration as `team apply` and `team approve` read it on stdin
// (DR7): the team, its LXC entries, and the bus address its default URL came from.
type Input struct {
	Team    Team
	LXC     []LXCMember
	Address string
}

// Inputs are the declaration's present teams, each with its own LXC entries, in declaration
// order.
func (d Declaration) Inputs() []Input {
	var out []Input
	for _, t := range d.Teams {
		if t.State != StatePresent {
			continue
		}
		in := Input{Team: t, Address: d.Address}
		for _, m := range d.LXC {
			if m.Team == t.ID {
				in.LXC = append(in.LXC, m)
			}
		}
		out = append(out, in)
	}
	return out
}

// RemoteInputs are the present teams served on another machine that hold a Remote LXC member,
// each with those members, in declaration order. The team carries its id, state, coordinator and
// duties alone: this machine installs nothing for it, so it has no install fields and no approval.
func (d Declaration) RemoteInputs() []Input {
	var out []Input
	for _, s := range d.Served {
		if s.State != StatePresent {
			continue
		}
		in := Input{Team: Team{ID: s.ID, State: StatePresent, Coordinator: s.Coordinator, Duties: s.Duties}}
		for _, m := range d.LXC {
			if m.Remote && m.Team == s.ID {
				in.LXC = append(in.LXC, m)
			}
		}
		if len(in.LXC) > 0 {
			out = append(out, in)
		}
	}
	return out
}

// Encode is the input as JSON, every default written out.
func (in Input) Encode() []byte {
	lxc := make([]proto.Value, 0, len(in.LXC))
	for _, m := range in.LXC {
		lxc = append(lxc, m.encode())
	}
	members := []proto.Member{
		proto.M(keyTeam, proto.Obj(append([]proto.Member{proto.M(keyState, proto.Str(string(StatePresent)))}, in.Team.members()...)...)),
		proto.M(keyLXCMembers, proto.Arr(lxc...)),
	}
	if in.Address != "" {
		members = append(members, proto.M(keyAddress, proto.Str(in.Address)))
	}
	return proto.Obj(members...).Compact()
}

func (m LXCMember) encode() proto.Value {
	members := []proto.Member{
		proto.M(keyTeam, proto.Str(m.Team.String())), proto.M(keyContainer, proto.Str(m.Container)),
		proto.M(keyUser, proto.Str(m.User.String())), proto.M(keyCheckout, proto.Str(m.Checkout)),
		proto.M(keySeat, proto.Int(int64(m.Seat))),
	}
	if m.Site != "" {
		members = append(members, proto.M(keySite, proto.Str(m.Site)))
	}
	members = append(members,
		proto.M(keyHumanText, proto.Bool(m.HumanText)), proto.M(keyService, proto.Bool(m.Service)),
		proto.M(keyState, proto.Str(string(m.State))))
	if m.FreshIfNoConversation {
		members = append(members, proto.M(keyFreshIfNoConversation, proto.Bool(true)))
	}
	return proto.Obj(members...)
}

// DecodeInput reads one team's input strictly (DR7): a present team, and LXC entries of that
// team only.
func DecodeInput(raw []byte) (Input, error) {
	v, err := parse(raw)
	if err != nil {
		return Input{}, err
	}
	f, err := node{v: v}.object([]string{keyTeam}, keyLXCMembers, keyAddress)
	if err != nil {
		return Input{}, err
	}
	var in Input
	if in.Address, err = f.optStr(keyAddress, ""); err != nil {
		return Input{}, err
	}
	if in.Address != "" && !validAddress(in.Address) {
		return Input{}, f.at(keyAddress).fail("is not an IP address in canonical form, or is unspecified")
	}
	if in.Team, err = readTeam(f.at(keyTeam), in.Address); err != nil {
		return Input{}, err
	}
	if in.Team.State != StatePresent {
		return Input{}, f.at(keyTeam).key(keyState).fail("must be present")
	}
	in.LXC, err = readLXC(f, keyLXCMembers, map[string]bool{in.Team.ID.String(): true}, nil)
	return in, err
}

// members is a present team's keys after `team` and before `state`'s place, defaults filled,
// in the canonical order (DR8).
func (t Team) members() []proto.Member {
	members := []proto.Member{
		proto.M(keyTeam, proto.Str(t.ID.String())), proto.M(keyName, proto.Str(t.Name)),
		proto.M(keyServerName, proto.Str(t.ServerName)), proto.M(keyPort, proto.Int(int64(t.Port))),
		proto.M(keyDescription, proto.Str(t.Description)), proto.M(keyNetworks, strArray(t.Networks)),
		proto.M(keyURL, proto.Str(t.URL)), proto.M(keyHumans, strArray(t.Humans)),
	}
	if t.Coordinator != "" {
		members = append(members, proto.M(keyCoordinator, proto.Str(t.Coordinator)))
	}
	if len(t.Standbys) > 0 {
		members = append(members, proto.M(keyStandbys, strArray(t.Standbys)))
	}
	if t.Comms != (proto.Comms{}) {
		members = append(members, proto.M(keyComms, commsObject(t.Comms)))
	}
	if len(t.Duties) > 0 {
		members = append(members, proto.M(keyDuties, dutiesValue(t.Duties)))
	}
	if !t.Policy.IsZero() {
		members = append(members, proto.M(keyPolicy, t.Policy.value()))
	}
	if len(t.Models) > 0 {
		members = append(members, proto.M(keyModels, modelsValue(t.Models)))
	}
	if len(t.Nicknames) > 0 {
		members = append(members, proto.M(keyNicknames, nicknamesValue(t.Nicknames)))
	}
	if len(t.ReceiptSenders) > 0 {
		members = append(members, proto.M(keyReceiptSenders, receiptSendersValue(t.ReceiptSenders)))
	}
	members = append(members, proto.M(keyTrust, t.Trust.Encode()))
	if t.Colour != "" {
		members = append(members, proto.M(keyColour, proto.Str(t.Colour)))
	}
	if t.CarriedFrom != "" {
		members = append(members, proto.M(keyCarriedFrom, proto.Str(t.CarriedFrom)))
	}
	return members
}

// Canonical is the team's `team.json` (DR8).
func (t Team) Canonical() []byte {
	return proto.Obj(append([]proto.Member{proto.M(keyVersion, proto.Int(teamFileVersion))}, t.members()...)...).Compact()
}

var teamFileKeys = []string{
	keyVersion, keyTeam, keyName, keyServerName, keyPort, keyDescription, keyNetworks,
	keyURL, keyHumans, keyTrust,
}

// fileVersion refuses a file whose `v` is not teamFileVersion, naming the version it has. It
// reads `v` before the keys are judged, so a version 1 file is refused for its version and not
// for the keys version 2 dropped. A file with no `v` is left to the key check.
func fileVersion(n node) error {
	v, ok := n.v.Get(keyVersion)
	if !ok {
		return nil
	}
	at := node{path: n.key(keyVersion).path, v: v}
	ver, err := at.integer()
	if err != nil {
		return err
	}
	if ver != teamFileVersion {
		return at.fail("is version " + strconv.FormatInt(ver, 10) + ", and only version " + strconv.Itoa(teamFileVersion) +
			" is read: it holds networks where version 1 held listen and allow_from")
	}
	return nil
}

// DecodeTeamFile reads a `team.json` strictly (DR8).
func DecodeTeamFile(raw []byte) (Team, error) {
	v, err := parse(raw)
	if err != nil {
		return Team{}, err
	}
	n := node{path: "team.json", v: v}
	if err = fileVersion(n); err != nil {
		return Team{}, err
	}
	f, err := n.object(teamFileKeys, keyCoordinator, keyStandbys, keyComms, keyDuties, keyPolicy, keyModels, keyNicknames, keyReceiptSenders, keyColour, keyCarriedFrom)
	if err != nil {
		return Team{}, err
	}
	t := Team{State: StatePresent}
	if t.ID, err = teamID(f.at(keyTeam)); err != nil {
		return Team{}, err
	}
	return t, readValues(&t, f, "")
}

func strArray(list []string) proto.Value {
	items := make([]proto.Value, 0, len(list))
	for _, s := range list {
		items = append(items, proto.Str(s))
	}
	return proto.Arr(items...)
}

// ID is the input's team id.
func (in Input) ID() paths.TeamID { return in.Team.ID }
