package engine

import (
	"context"
	"errors"
	"slices"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/exits"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/records"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/state"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/team"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/member/wire"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

const (
	msgLinkUnknown  exits.Template = "this member holds no record of message {} in team {}, so its room is not known; a message delivered to it, pending or dropped, a say or ping it sent to an agent, or a question it coordinates has one; for any other message, build its link from the room_id and server of its room's record in teamchat status"
	msgLinkNoRoster exits.Template = "team {}'s roster is not verified yet, so its {} room's id is not known; run status, and ask again once the team shows trusted"
	msgLinkNoRoom   exits.Template = "team {}'s roster names no {} room now, so message {} has no link; run status, and tell a human if the team should have that room"
)

// permalink is Plan 00271 Task 2.6: the matrix.to link of a message this member holds a record
// of (a delivery, a pending item, a drop, a say or ping it sent in main to an agent, or, for the
// coordinator, a question or a human post its question index holds; a report, a question
// thread post or a say to humans alone is not recorded), in the room that record names: main's id from the seat,
// a side room's from the verified roster, the team's server as via, built as the digest builds
// its lines (matrixLink).
func (e *Engine) permalink(ctx context.Context, a wire.PermalinkArgs, out RecordWriter) wire.Done {
	t, tm, err := e.single(ctx, a.Team, a.ID)
	if err != nil {
		return doneOf(err)
	}
	var (
		purpose string
		known   bool
		self    string
		main    string
	)
	if err := e.do(ctx, func() {
		h := e.teams[t]
		if h == nil || h.removed {
			return
		}
		self, main = h.userID, h.anchors.MainRoom
		if h.store != nil {
			purpose, known = storedRoom(h.store, a.ID)
		}
	}); err != nil {
		return internal(err)
	}
	roster, verified := tm.Notices().Roster()
	if !known && verified {
		if known, err = coordinatesQuestion(ctx, tm, roster, self, a.ID); err != nil {
			return teamDone(t, err)
		}
		purpose = proto.PurposeQuestions
	}
	if !known {
		return doneOf(exits.New(exits.CodeNotFound, &t, msgLinkUnknown, exits.Name(a.ID), exits.Team(t)))
	}
	room := shownRoomID(teamView{mainRoom: main}, roster, purpose)
	switch {
	case room == "" && !verified:
		return doneOf(exits.New(exits.CodeNotReady, &t, msgLinkNoRoster, exits.Team(t), exits.Words(purpose)))
	case room == "":
		return doneOf(exits.New(exits.CodeUntrusted, &t, msgLinkNoRoom, exits.Team(t), exits.Words(purpose), exits.Name(a.ID)))
	}
	return writeRecords(out, records.Permalink{Team: t, ID: a.ID, Room: purpose, URL: matrixLink(room, a.ID, paths.ServerName(t))})
}

// storedRoom is the room (a purpose) of the store's record of event id: a delivered, pending or
// dropped item names its own; this member's own sends are main's.
func storedRoom(s *state.Store, id string) (string, bool) {
	if i := slices.IndexFunc(s.Ledger, func(l state.Ledger) bool { return l.ID == id }); i >= 0 {
		return s.Ledger[i].Room, true
	}
	if i := slices.IndexFunc(s.Pending, func(p state.Pending) bool { return p.ID == id }); i >= 0 {
		return s.Pending[i].Room, true
	}
	if i := slices.IndexFunc(s.Dropped, func(d state.Dropped) bool { return d.ID == id }); i >= 0 {
		return s.Dropped[i].Room, true
	}
	if len(s.SentOf(id)) > 0 {
		return proto.PurposeMain, true
	}
	return "", false
}

// coordinatesQuestion is whether this member coordinates the team and its question index holds
// event id as a question or a human post it folded; a member that does not has no index to ask,
// and neither does one whose team has not taken up the questions room yet (a role refusal,
// which would name posting as the cause).
func coordinatesQuestion(ctx context.Context, tm team.Team, roster proto.Roster, self, id string) (bool, error) {
	if c, ok := roster.Coordinator(); !ok || c != self || roster.Rooms.Questions == "" {
		return false, nil
	}
	view, err := indexView(ctx, sendTeam{tm: tm})
	if e, ok := errors.AsType[*exits.Error](err); ok && e.Code == exits.CodeRole {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	x := view.Index
	if _, seen := x.Attachment(id); seen {
		return true, nil
	}
	for n := int64(1); n < x.Next(); n++ {
		if q, ok := x.Question(n); ok && q.EventID == id {
			return true, nil
		}
	}
	return false, nil
}
