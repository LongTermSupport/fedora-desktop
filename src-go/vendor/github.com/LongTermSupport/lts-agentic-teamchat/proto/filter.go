package proto

import (
	"maps"
	"slices"
)

// timelineLimit is B 2.6 step 03's page size (A 6.10).
const timelineLimit = 100

// TypingType is the ephemeral event the sync filter asks for: the users typing in a room.
const TypingType = "m.typing"

var (
	// StateTypes are the trust types of A 6.5, which the state section keeps (with
	// `lazy_load_members` off this member's own `m.room.member` always comes), and main's two
	// facts the member reads (n3e-D5): the topic (MainDescription) and the colour override
	// (MainColour). A change to either in the timeline triggers a verification, which is where
	// they are read again.
	StateTypes = []string{CreateType, PowerLevelsType, JoinRulesType, RosterType, LinkType, MemberType, topicType, ColourType}
	// TimelineTypes are what 7.6 judges (messages, and the admin's redactions) and the trust
	// types.
	TimelineTypes = append([]string{MessageType, RedactionType}, StateTypes...)
)

// SyncFilter is this member's sync filter (A 6.10): main for a worker or the probe, main and
// questions for the non-parked coordinator whose questions room is ready (QS3, n3f G5);
// presence of the team's humans and members only; ephemeral m.typing alone (a human typing holds
// their delivery, Plan 00008); no account data.
func SyncFilter(r Roster, a Anchors, questionsReady bool) Value {
	return syncFilter(r, a, timelineLimit, questionsReady, false)
}

// SyncFilterMail is SyncFilter for a seat that may have joined mail-in: the room seat's filter
// names mail-in beside main once mailRead says it has joined the room and its state verified
// (Plan 00024 Task 1.6), and never before, so no event of the room is read that the seat has not
// the right to believe. No other seat's filter names a mail room, whatever mailRead says.
func SyncFilterMail(r Roster, a Anchors, questionsReady, mailRead bool) Value {
	return syncFilter(r, a, timelineLimit, questionsReady, mailRead)
}

// SyncFilterReAdd is SyncFilter with timeline.limit 0: SY1 (c)'s first sync after a re-add,
// which takes the room's state and none of the history it missed (n3-D5).
func SyncFilterReAdd(r Roster, a Anchors, questionsReady bool) Value {
	return syncFilter(r, a, 0, questionsReady, false)
}

// SyncFilterReAddMail is SyncFilterReAdd with SyncFilterMail's mail-in rule.
func SyncFilterReAddMail(r Roster, a Anchors, questionsReady, mailRead bool) Value {
	return syncFilter(r, a, 0, questionsReady, mailRead)
}

// readsQuestions is whether self syncs the questions room: the non-parked coordinator and the
// non-parked liaison do, every other member reads an answer by its event ID.
func readsQuestions(r Roster, self string) bool {
	if coordinator, ok := r.Coordinator(); ok && coordinator == self {
		return true
	}
	liaison, ok := r.Liaison()
	return ok && liaison == self
}

func syncFilter(r Roster, a Anchors, limit int64, questionsReady, mailRead bool) Value {
	rooms := []Value{Str(a.MainRoom)}
	if readsQuestions(r, a.Self) && questionsReady {
		rooms = append(rooms, Str(r.Rooms.Questions))
	}
	if liaison, ok := r.Liaison(); ok && liaison == a.Self && questionsReady {
		rooms = append(rooms, Str(r.Rooms.Reports))
	}
	if mailRead && r.Comms.KindOf(a.Self) == KindRoomSeat && r.Rooms.MailIn != "" {
		// The room seat reads the proxy's mail in mail-in beside main, which it keeps for the roster.
		rooms = append(rooms, Str(r.Rooms.MailIn))
	}
	none := Obj(M("types", Arr()))
	return Obj(
		M("account_data", none),
		M("event_format", Str("client")),
		M("presence", Obj(M("senders", strArray(sortedUnion(r.Humans, slices.Collect(maps.Keys(r.Members))))))),
		M("room", Obj(
			M("rooms", Arr(rooms...)),
			M("timeline", Obj(M("types", strArray(TimelineTypes)), M("limit", Int(limit)))),
			M("state", Obj(M("types", strArray(StateTypes)), M("lazy_load_members", Bool(false)))),
			M("ephemeral", Obj(M("types", Arr(Str(TypingType))))),
			M("account_data", none),
		)),
	)
}
