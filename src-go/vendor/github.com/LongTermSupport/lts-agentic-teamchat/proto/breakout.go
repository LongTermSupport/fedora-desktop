package proto

import (
	"errors"
	"slices"
)

// PurposeBreakout is the purpose of a breakout room (Plan 00028): one subject, opened by the
// team's coordinator, with the people it names. It is no purpose of the team's own rooms, so it is
// in neither HumanPurposes nor AgentPurposes and Purposes never lists it: the team's four rooms
// stay what they were.
const PurposeBreakout = "breakout"

// Origin is the room an item came from: a purpose of the team's own rooms, or PurposeBreakout with
// the id of that breakout room.
type Origin struct{ Purpose, Room string }

// AnsweringIn is o as the answer to an item of origin: an item of a breakout room is answered in
// that room, by its id, and an item of any other room is answered where o already goes. An origin
// that is no room of the team's, a breakout origin that names no room, or a team room's origin
// that names one, is refused, so no reply goes to a room it does not answer. An Outgoing that
// already names a breakout room stays in it: it is answered to that room again, and to no other,
// and an answer to a team room's item is refused for it.
//
// The origin is the caller's: it is built from the store's record of the item, never from the
// event's own content, since nothing here can tell a room id from any other string.
func (o Outgoing) AnsweringIn(origin Origin) (Outgoing, error) {
	switch {
	case origin.Purpose == PurposeBreakout && origin.Room == "":
		return Outgoing{}, errors.New("teamchat breakout room: the item came from a breakout room that is not named")
	case origin.Purpose == PurposeBreakout:
		if o.Room != "" && o.Room != origin.Room {
			return Outgoing{}, errors.New("teamchat breakout room: the reply is already in another breakout room")
		}
		o.Purpose, o.Room = PurposeBreakout, origin.Room
		return o, nil
	case !slices.Contains(Purposes(), origin.Purpose):
		return Outgoing{}, errors.New("teamchat breakout room: the item came from no room of the team's")
	case origin.Room != "":
		return Outgoing{}, errors.New("teamchat breakout room: a room of the team's own has no breakout room id")
	case o.Room != "":
		return Outgoing{}, errors.New("teamchat breakout room: the reply is in a breakout room, not the team's")
	}
	return o, nil
}

// BreakoutSpec is a breakout room as the rooms engine must make it: its members are the team's
// open coordinator and invitees, and only those. Every invitee is named by the team's own
// records (CheckAdHocInvitees against own alone: a seat of another team is out of this slice).
// The spec never grants a role: a declared human among the members is at a human's level and
// everyone else at none, the room's join rule is invite, and inviting, kicking and every state
// change stay the admin's. id empty means create the room; mainID is the team's main room it is
// linked to. The headline is a description's form (ValidDescription).
func BreakoutSpec(server string, own Roster, id, mainID, headline string, invitees []string) (RoomSpec, error) {
	if !ValidDescription(headline) {
		return RoomSpec{}, errors.New("teamchat breakout room: the headline is not 1 to 120 characters, trimmed, free of control characters")
	}
	coordinator, open := own.Coordinator()
	if !open {
		return RoomSpec{}, errors.New("teamchat breakout room: the team has no open coordinator to lead it")
	}
	if _, err := CheckAdHocInvitees(server, own, nil, invitees); err != nil {
		return RoomSpec{}, err
	}
	members := sortedUnion([]string{coordinator}, invitees)
	humans := slices.DeleteFunc(slices.Clone(members), func(m string) bool { return !slices.Contains(own.Humans, m) })
	join := Obj(M("join_rule", Str("invite")))
	power := powerLevels(humans, humanMainLevel, agentMainLevel, closedLevel, agentMainLevel)
	return RoomSpec{
		Purpose: PurposeBreakout, RoomID: id, RoomVersion: RoomVersion,
		State:   append(commonState(own.Name+" · "+headline, headline, join, power), link(own.Team, PurposeBreakout, mainID)),
		Members: members,
		Invite:  members,
	}, nil
}
