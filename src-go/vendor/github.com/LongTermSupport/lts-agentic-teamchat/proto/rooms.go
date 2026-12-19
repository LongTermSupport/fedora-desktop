package proto

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/colour"
)

// The room purposes of A 4.1, and meta, the agents' own room for their traffic to each other
// that no human reads (delivery receipts).
const (
	PurposeMain      = "main"
	PurposeReports   = "reports"
	PurposeQuestions = "questions"
	PurposeMeta      = "meta"
)

// The two closed sets of room purposes, by audience. A human purpose's room is one humans are
// in, and is named for the team; an agent purpose's room holds the team's agents only and is
// named "<team> · agents · <purpose>". Agent-to-agent traffic goes only to an agent room.
var (
	HumanPurposes = []string{PurposeMain, PurposeReports, PurposeQuestions}
	AgentPurposes = []string{PurposeMeta}
)

// Purposes is every room purpose, in A 5.2's creation order.
func Purposes() []string { return slices.Concat(HumanPurposes, AgentPurposes) }

// HumanPurpose is whether purpose is one of the human rooms'.
func HumanPurpose(purpose string) bool { return slices.Contains(HumanPurposes, purpose) }

// agentRoomName is an agent room's name: the agents' segment marks it as no human's.
func agentRoomName(team, purpose string) string { return team + " · agents · " + purpose }

// The state types this package writes or reads (A 4, 5).
const (
	LinkType        = "teamchat.room"
	CreateType      = "m.room.create"
	PowerLevelsType = "m.room.power_levels"
	JoinRulesType   = "m.room.join_rules"
	MemberType      = "m.room.member"
	MessageType     = "m.room.message"
	RedactionType   = "m.room.redaction"
	nameType        = "m.room.name"
	topicType       = "m.room.topic"
	historyType     = "m.room.history_visibility"
	guestType       = "m.room.guest_access"
)

// RoomVersion is the room version of every team room (A 4.1).
const RoomVersion = "12"

// The fixed topics of A 4.4.
const (
	defaultMainTopic = "Agent team: the team's agents and the humans who direct them. Mention an agent to reach it."
	metaTopic        = "The team's agents' traffic to each other, such as delivery receipts. Agents only; no human is in this room."
	reportsTopic     = "Reports from the team's agents, for you to read. To reach an agent, write in the main room; " +
		"answer questions in the questions room."
	closedTopic   = "This team has no coordinator now, so only the humans may write in this room."
	maxTopicRunes = 120
)

// The power levels of A 4.2: everything closed at 100, `m.room.message` opened alone.
const (
	closedLevel        = 100
	humanMainLevel     = 50
	agentReportsLevel  = 10
	humanReportsLevel  = 0
	agentMainLevel     = 0
	mainRoomMentionLvl = 50
)

// RoomIDs are the IDs of the rooms that exist; empty for one not yet created.
type RoomIDs struct {
	Main, Reports, Questions, Meta string
}

// PurposeRoom is one room: its purpose and its ID, empty when not yet created.
type PurposeRoom struct{ Purpose, ID string }

// List is every room, known or not, in Purposes' order.
func (ids RoomIDs) List() []PurposeRoom {
	return []PurposeRoom{{PurposeMain, ids.Main}, {PurposeReports, ids.Reports}, {PurposeQuestions, ids.Questions}, {PurposeMeta, ids.Meta}}
}

// Known is the rooms that exist, in Purposes' order.
func (ids RoomIDs) Known() []PurposeRoom {
	return slices.DeleteFunc(ids.List(), func(r PurposeRoom) bool { return r.ID == "" })
}

// Slot is where purpose's room ID is kept, or nil for a purpose that is not a room's.
func (ids *RoomIDs) Slot(purpose string) *string {
	switch purpose {
	case PurposeMain:
		return &ids.Main
	case PurposeReports:
		return &ids.Reports
	case PurposeQuestions:
		return &ids.Questions
	case PurposeMeta:
		return &ids.Meta
	}
	return nil
}

// StateEvent is one state event: what a spec wants in a room, or what a room's state holds.
// Sender and EventID are read only by verification.
type StateEvent struct {
	Type, StateKey, Sender, EventID string
	Content                         Value
}

// RoomSpec is one room as C's rooms engine must make it (A 4, 5.2; seam 13). RoomID empty
// means create it, at RoomVersion, with State as its initial state and no encryption, alias
// or extra creator. Members is everyone who belongs in the room; Invite is whom the admin
// invites, nil until the roster is written (A 5.2). C kicks anyone joined outside Members.
type RoomSpec struct {
	Purpose     string
	RoomID      string
	RoomVersion string
	State       []StateEvent
	Members     []string
	Invite      []string
}

// Desired is the team's rooms as specs, in A 5.2's creation order: main with no roster, then
// each side room with its link (meta last, so re-running it for a team made before meta asks
// for meta alone), and only once all four exist the roster in main and the invitations. C asks again after each room it creates, so the specs come back in that order.
// description is the main topic's team description; one that fails ValidDescription is
// replaced by the default topic. colour is the team's declared colour override as stored hex,
// written in main as ColourContent; "" (or anything not stored hex) writes no colour event, so
// clearing one that exists is the caller's (C8).
func Desired(server string, r Roster, ids RoomIDs, description, colour string) []RoomSpec {
	full := ids.Main != "" && ids.Reports != "" && ids.Questions != "" && ids.Meta != ""
	r.Rooms = SideRooms{Reports: ids.Reports, Questions: ids.Questions, Meta: ids.Meta}
	specs := []RoomSpec{mainSpec(r, ids.Main, description, colour, full)}
	if ids.Main == "" {
		return specs
	}
	specs = append(specs, reportsSpec(r, ids.Reports, ids.Main, full))
	if ids.Reports == "" {
		return specs
	}
	specs = append(specs, questionsSpec(server, r, ids.Questions, ids.Main, full))
	if ids.Questions == "" {
		return specs
	}
	return append(specs, metaSpec(r, ids.Meta, ids.Main))
}

func mainSpec(r Roster, id, description, hex string, full bool) RoomSpec {
	topic := defaultMainTopic
	if ValidDescription(description) {
		topic = description
	}
	s := RoomSpec{
		Purpose: PurposeMain, RoomID: id, RoomVersion: RoomVersion,
		State:   commonState(r.Name, topic, Obj(M("join_rule", Str("invite"))), mainPowerLevels(r.Humans)),
		Members: sortedUnion(r.Humans, slices.Collect(maps.Keys(r.Members))),
	}
	if colour.Stored(hex) {
		s.State = append(s.State, StateEvent{Type: ColourType, Content: ColourContent(hex)})
	}
	if full {
		s.State = append(s.State, StateEvent{Type: RosterType, Content: r.Encode()})
		s.Invite = s.Members
	}
	return s
}

// throughMain is the join rule of the rooms a member joins itself: anyone in main may.
func throughMain(mainID string) Value {
	return Obj(M("join_rule", Str("restricted")), M("allow", Arr(Obj(
		M("type", Str("m.room_membership")), M("room_id", Str(mainID)),
	))))
}

func reportsSpec(r Roster, id, mainID string, full bool) RoomSpec {
	join := throughMain(mainID)
	s := RoomSpec{
		Purpose: PurposeReports, RoomID: id, RoomVersion: RoomVersion,
		State:   append(commonState(r.Name+" · reports", reportsTopic, join, reportsPowerLevels(r.Humans)), link(r.Team, PurposeReports, mainID)),
		Members: sortedUnion(r.Humans, slices.Collect(maps.Keys(r.Members))),
	}
	if full {
		s.Invite = sortedUnion(r.Humans, nil)
	}
	return s
}

// metaSpec is the agents' room: every member and no human, each member joining itself through
// main as for reports, so the admin invites nobody; a human who joins is kicked as not a member.
// Members post at 10, as in reports.
func metaSpec(r Roster, id, mainID string) RoomSpec {
	power := powerLevels(nil, 0, agentReportsLevel, closedLevel, agentReportsLevel)
	return RoomSpec{
		Purpose: PurposeMeta, RoomID: id, RoomVersion: RoomVersion,
		State: append(commonState(agentRoomName(r.Name, PurposeMeta), metaTopic, throughMain(mainID), power),
			link(r.Team, PurposeMeta, mainID)),
		Members: sortedUnion(nil, slices.Collect(maps.Keys(r.Members))),
	}
}

// standingClause is the words the questions topic adds after the coordinator's handle when the
// coordinator is a declared standby leading in the primary's place: ", standing in for P,". It is
// "" when the primary leads or when the roster names no stand-in, so a team with no standby keeps
// the topic it had (Plan 00002 Task 1.9).
func standingClause(server string, r Roster, coordinator string) string {
	fo := r.Failover
	if fo.Primary == "" || fo.Primary == coordinator || !slices.Contains(fo.Standbys, coordinator) {
		return ""
	}
	primary, ok := Localpart(fo.Primary, server)
	if !ok {
		return ""
	}
	return ", standing in for " + primary + ","
}

// questionsSpec holds the humans and every non-parked member (A 4.1): the members read answers
// by event ID, and only the humans and the coordinator post, by power level. Messages are at 50
// in every state, so a declared human (at 50) can always post and an agent (at 0) cannot; while
// the roster names a non-parked coordinator it is listed at 50 beside them, and with none the
// topic says so and the humans alone post (A 4.2, 4.3).
func questionsSpec(server string, r Roster, id, mainID string, full bool) RoomSpec {
	topic := closedTopic
	power := powerLevels(r.Humans, humanMainLevel, agentMainLevel, mainRoomMentionLvl, humanMainLevel)
	if coordinator, open := r.Coordinator(); open {
		posters := []string{coordinator}
		liaison, hasLiaison := r.Liaison()
		if hasLiaison {
			posters = append(posters, liaison)
		}
		if handle, ok := Localpart(coordinator, server); ok {
			handle += standingClause(server, r, coordinator)
			topic = "Questions the coordinator " + handle +
				" could not answer itself. Answer here; the coordinator reads every message in this room."
			if liaisonHandle, named := Localpart(liaison, server); hasLiaison && named {
				topic = "Questions the coordinator " + handle + " could not answer itself. Answer here; the liaison " +
					liaisonHandle + " carries them to the human, and the coordinator reads every message in this room."
			}
		}
		power = powerLevels(sortedUnion(r.Humans, posters), humanMainLevel, agentMainLevel, mainRoomMentionLvl, humanMainLevel)
	}
	var readers []string
	for member, m := range r.Members {
		if !m.Parked {
			readers = append(readers, member)
		}
	}
	join := Obj(M("join_rule", Str("invite")))
	s := RoomSpec{
		Purpose: PurposeQuestions, RoomID: id, RoomVersion: RoomVersion,
		State:   append(commonState(r.Name+" · questions", topic, join, power), link(r.Team, PurposeQuestions, mainID)),
		Members: sortedUnion(r.Humans, readers),
	}
	if full {
		s.Invite = s.Members
	}
	return s
}

// link is a side room's `teamchat.room` (A 5.3).
func link(team, purpose, mainID string) StateEvent {
	return StateEvent{Type: LinkType, Content: Obj(
		M("v", Int(WireMajor)), M("team", Str(team)), M("purpose", Str(purpose)), M("main", Str(mainID)),
	)}
}

func commonState(name, topic string, join, power Value) []StateEvent {
	return []StateEvent{
		{Type: nameType, Content: Obj(M("name", Str(name)))},
		{Type: topicType, Content: Obj(M("topic", Str(topic)))},
		{Type: JoinRulesType, Content: join},
		{Type: PowerLevelsType, Content: power},
		{Type: historyType, Content: Obj(M("history_visibility", Str("shared")))},
		{Type: guestType, Content: Obj(M("guest_access", Str("forbidden")))},
	}
}

// mainPowerLevels is A 4.2's main-room form, humans at 50, messages open to everyone.
func mainPowerLevels(humans []string) Value {
	return powerLevels(humans, humanMainLevel, agentMainLevel, mainRoomMentionLvl, agentMainLevel)
}

func reportsPowerLevels(humans []string) Value {
	return powerLevels(humans, humanReportsLevel, agentReportsLevel, closedLevel, agentReportsLevel)
}

// powerLevels lists each of posters at level in `users`.
func powerLevels(posters []string, level, usersDefault, roomMention, messageLevel int64) Value {
	users := make([]Member, 0, len(posters))
	for _, h := range sortedUnion(posters, nil) {
		users = append(users, M(h, Int(level)))
	}
	return Obj(
		M("users", Obj(users...)), M("users_default", Int(usersDefault)),
		M("events_default", Int(closedLevel)), M("state_default", Int(closedLevel)),
		M("invite", Int(closedLevel)), M("kick", Int(closedLevel)), M("ban", Int(closedLevel)),
		M("redact", Int(closedLevel)), M("notifications", Obj(M("room", Int(roomMention)))),
		M("events", Obj(M(MessageType, Int(messageLevel)))),
	)
}

func sortedUnion(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

// MembershipDiff is whom to invite (in desired, not current) and whom to kick (in current, not
// desired), the admin never in either.
func MembershipDiff(desired, current []string, server string) ([]string, []string) {
	admin := AdminID(server)
	var invite, kick []string
	for _, id := range sortedUnion(desired, nil) {
		if id != admin && !slices.Contains(current, id) {
			invite = append(invite, id)
		}
	}
	for _, id := range sortedUnion(current, nil) {
		if id != admin && !slices.Contains(desired, id) {
			kick = append(kick, id)
		}
	}
	return invite, kick
}

// ValidDescription is P16's team description (A 4.4): 1-120 code points, no control or format
// character, equal to its trimmed self.
func ValidDescription(s string) bool {
	if !utf8.ValidString(s) || s != strings.TrimSpace(s) {
		return false
	}
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			return false
		}
		n++
	}
	return n >= 1 && n <= maxTopicRunes
}
